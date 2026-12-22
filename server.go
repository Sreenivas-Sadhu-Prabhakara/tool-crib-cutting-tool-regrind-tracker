package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/tool-crib-cutting-tool-regrind-tracker/internal/crib"
)

const maxBodyBytes = 1 << 20

// Server serves the embedded interface and a JSON API over one Store.
type Server struct {
	store *Store
	now   func() time.Time // the clock, replaceable in tests
	next  http.Handler
}

// NewServer builds the router. Writes sent by another website open in the same
// browser are refused.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, now: time.Now}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(ui))
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/history.csv", s.handleCSV)
	mux.HandleFunc("POST /api/entry", s.handleEntry)
	s.next = http.NewCrossOriginProtection().Handler(mux)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.next.ServeHTTP(w, r)
}

type stateResponse struct {
	Today     string            `json:"today"`
	DataFile  string            `json:"dataFile"`
	Currency  string            `json:"currency"`
	Stock     []crib.StockRow   `json:"stock"`
	Held      []crib.HeldRow    `json:"held"`
	Tools     []crib.UnitRow    `json:"tools"`
	Costs     []crib.CostRow    `json:"costs"`
	LostCost  crib.Money        `json:"lostCost"`
	Operators []operatorRow     `json:"operators"`
	History   []crib.HistoryRow `json:"history"`
}

type operatorRow struct {
	ID int `json:"id"`
	crib.Person
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	today := s.now().Format(time.DateOnly)
	s.store.Read(func(log []crib.Entry, st *crib.State) {
		people := []operatorRow{}
		for _, o := range st.Operators {
			people = append(people, operatorRow{o.ID, o.Person})
		}
		costs, lost := st.Costs(), crib.Money(0)
		for _, c := range costs {
			lost += c.LostCost
		}
		writeJSON(w, http.StatusOK, stateResponse{
			Today: today, DataFile: s.store.Path(), Currency: st.Currency, Operators: people,
			Stock: st.Stock(), Held: st.Held(today), Tools: st.Tools(today), Costs: costs, LostCost: lost, History: st.History(log),
		})
	})
}

func (s *Server) handleCSV(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="tool-crib-history.csv"`)
	s.store.Read(func(log []crib.Entry, st *crib.State) { _ = st.WriteHistoryCSV(w, log) })
}

func (s *Server) handleEntry(w http.ResponseWriter, r *http.Request) {
	var e crib.Entry
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&e); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("could not read the entry: %v", err)})
		return
	}
	say, err := s.store.Record(e, s.now())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"say": say})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
