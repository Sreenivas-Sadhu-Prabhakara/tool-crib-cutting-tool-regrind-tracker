package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func open(t *testing.T, path string) *Server {
	t.Helper()
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, ui)
	s.now = func() time.Time { return time.Date(2026, 3, 31, 9, 0, 0, 0, time.UTC) }
	return s
}

func call(s *Server, method, path, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func post(t *testing.T, s *Server, want int, body string) string {
	t.Helper()
	w := call(s, "POST", "/api/entry", body)
	if w.Code != want {
		t.Fatalf("%s: got %d %s", body, w.Code, w.Body)
	}
	return w.Body.String()
}

func TestEntriesSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crib-data.json")
	s := open(t, path)
	post(t, s, 200, `{"kind":"currency","currency":"PHP"}`)
	post(t, s, 200, `{"kind":"operator","person":{"name":"Jun","left":false}}`)
	post(t, s, 200, `{"kind":"item","def":{"code":"DR8","name":"8 mm drill","numbered":true,"edges":0,"min":1,"orderTo":3,"maxRegrinds":4,"measure":"length","newSize":"117","minSize":"95","dropped":false}}`)
	if say := post(t, s, 200, `{"kind":"receive","on":"2026-03-30","item":3,"qty":2,"price":"1,250.50"}`); !strings.Contains(say, "PHP 2501.00") || !strings.Contains(say, "DR8-001, DR8-002") {
		t.Fatal(say)
	}
	post(t, s, 200, `{"kind":"issue","on":"2026-03-30","unit":"DR8-001","operator":2}`)
	if say := post(t, s, 400, `{"kind":"receive","on":"2026-03-30","item":3,"qty":2,"price":1250.50}`); !strings.Contains(say, "text like") {
		t.Fatal(say)
	}
	post(t, s, 400, `{"kind":"issue","on":"2026-03-30","unit":"DR8-001","operator":2}`)
	post(t, s, 400, `{"kind":"delete","on":"2026-03-30"}`)

	before := call(s, "GET", "/api/state", "").Body.String()
	if after := call(open(t, path), "GET", "/api/state", "").Body.String(); after != before {
		t.Fatalf("changed by a restart:\n%s\n%s", before, after)
	}
	var state stateResponse
	if err := json.Unmarshal([]byte(before), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.History) != 5 || len(state.Held) != 1 || state.Held[0].Days != 1 || state.Stock[0].Ready != 1 {
		t.Fatalf("%+v", state)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the file must be private: %v %v", info.Mode(), err)
	}
	if csv := call(s, "GET", "/api/history.csv", "").Body.String(); !strings.Contains(csv, "Issued DR8-001 to Jun") {
		t.Fatal(csv)
	}
}

// A damaged file opened as an empty crib would say "nothing is out".
func TestDamagedFilesAreRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crib-data.json")
	for name, content := range map[string]string{
		"empty":      "",
		"cut short":  `{"format":"tool-crib-v1","entries":[{"seq":1`,
		"other":      `{"format":"tool-crib-v9","entries":[]}`,
		"new field":  `{"format":"tool-crib-v1","entries":[],"extra":1}`,
		"no entries": `{"format":"tool-crib-v1"}`,
		"trailing":   `{"format":"tool-crib-v1","entries":[{"seq":1,"at":"","on":"2026-03-01","kind":"currency","currency":"INR"}]}{"seq":2}`,
		"line gone":  `{"format":"tool-crib-v1","entries":[{"seq":2,"at":"","on":"2026-03-01","kind":"currency","currency":"INR"}]}`,
		"impossible": `{"format":"tool-crib-v1","entries":[{"seq":1,"at":"","on":"2026-03-01","kind":"issue","item":9,"qty":1}]}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s: opened without a word", name)
		}
	}
}

func TestAFailedSaveIsNotShownAsSaved(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	s := open(t, filepath.Join(dir, "crib-data.json"))
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if say := post(t, s, 400, `{"kind":"currency","currency":"INR"}`); !strings.Contains(say, "NOT SAVED") {
		t.Fatal(say)
	}
	if state := call(s, "GET", "/api/state", "").Body.String(); !strings.Contains(state, `"history":[]`) {
		t.Fatalf("an unsaved entry is on show: %s", state)
	}
}

func TestOtherWebsitesCannotWrite(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "crib-data.json"))
	w := call(s, "POST", "/api/entry", `{"kind":"currency","currency":"INR"}`, "Sec-Fetch-Site", "cross-site")
	if w.Code != http.StatusForbidden {
		t.Fatalf("got %d", w.Code)
	}
}
