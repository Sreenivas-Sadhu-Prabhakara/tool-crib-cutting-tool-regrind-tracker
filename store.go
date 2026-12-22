package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/tool-crib-cutting-tool-regrind-tracker/internal/crib"
)

// fileFormat is written into the data file, so a later version can tell which
// rules the entries were recorded under.
const fileFormat = "tool-crib-v1"

type dataFile struct {
	Format  string       `json:"format"`
	Entries []crib.Entry `json:"entries"`
}

// Store keeps the log in memory and in one plain JSON file. Writes go to a
// temporary file in the same directory which is then renamed over the old one,
// so a crash or a full disk leaves the previous good file intact.
type Store struct {
	mu    sync.RWMutex
	path  string
	log   []crib.Entry
	state *crib.State
}

// OpenStore loads and replays the data file. A missing file is an empty crib.
// A damaged one is an error: opening it as empty would show "nothing is out".
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute}
	raw, err := os.ReadFile(absolute)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("could not read the data file: %w", err)
	}
	if err == nil {
		var file dataFile
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&file); err != nil {
			return nil, fmt.Errorf("the data file %s is damaged, restore a backup: %w", absolute, err)
		}
		if _, err := decoder.Token(); err != io.EOF {
			return nil, fmt.Errorf("the data file %s is damaged, restore a backup: there is more after its end", absolute)
		}
		if file.Format != fileFormat {
			return nil, fmt.Errorf("the data file %s has format %q; this version reads %q", absolute, file.Format, fileFormat)
		}
		if len(file.Entries) == 0 {
			return nil, fmt.Errorf("the data file %s is damaged, restore a backup: it has no entries", absolute)
		}
		s.log = file.Entries
	}
	if s.state, err = crib.Replay(s.log); err != nil {
		return nil, fmt.Errorf("the data file %s does not add up, restore a backup: %w", absolute, err)
	}
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Read runs fn under a read lock. fn must not keep or change what it is given.
func (s *Store) Read(fn func(log []crib.Entry, state *crib.State)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.log, s.state)
}

// Record adds one entry and returns it with what to tell the user. Memory only
// moves on once the file is safely written.
func (s *Store) Record(e crib.Entry, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	log, state, err := crib.Record(s.log, e, now)
	if err != nil {
		return "", err
	}
	if err := s.save(log); err != nil {
		return "", fmt.Errorf("NOT SAVED: %w", err)
	}
	s.log, s.state = log, state
	return state.Say(log[len(log)-1]), nil
}

func (s *Store) save(log []crib.Entry) error {
	raw, err := json.MarshalIndent(dataFile{fileFormat, log}, "", " ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), filepath.Base(s.path)+".tmp-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // harmless once the rename has happened
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
