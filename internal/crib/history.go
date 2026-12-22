package crib

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
)

// HistoryRow is one line of the log in words.
type HistoryRow struct {
	Entry       Entry  `json:"entry"`
	Text        string `json:"text"`
	CorrectedBy int    `json:"correctedBy"` // the correction now standing in its place
}

// History is every line ever written, newest first, mistakes included.
func (s *State) History(log []Entry) []HistoryRow {
	latest := map[int]int{}
	for _, e := range log {
		if e.Corrects != 0 {
			latest[e.Corrects] = e.Seq
		}
	}
	rows := make([]HistoryRow, 0, len(log))
	for i := len(log) - 1; i >= 0; i-- {
		e := log[i]
		row := HistoryRow{Entry: e, Text: s.Describe(e), CorrectedBy: latest[e.Seq]}
		if last := latest[e.Corrects]; e.Corrects != 0 && last != e.Seq {
			row.CorrectedBy = last
		}
		rows = append(rows, row)
	}
	return rows
}

// WriteHistoryCSV writes the log oldest first.
func (s *State) WriteHistoryCSV(w io.Writer, log []Entry) error {
	out := csv.NewWriter(w)
	_ = out.Write([]string{"entry", "typed_in_at", "happened_on", "kind", "what", "corrects", "reason", "corrected_by"})
	rows := s.History(log)
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		_ = out.Write([]string{strconv.Itoa(r.Entry.Seq), r.Entry.At, r.Entry.On, r.Entry.Kind, cell(r.Text), number(r.Entry.Corrects), cell(r.Entry.Reason), number(r.CorrectedBy)})
	}
	out.Flush()
	return out.Error()
}

func number(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// cell stops a spreadsheet from running typed text as a formula.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
