// Package library stores episode editions and their playback positions in a single user file.
package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/jsonfile"
)

type Progress struct {
	Seconds  float64 `json:"seconds"`
	Duration float64 `json:"duration"`
	Updated  int64   `json:"updated"`
}

type State struct {
	Version  int                 `json:"version"`
	Editions []editions.Edition  `json:"editions"`
	Progress map[string]Progress `json:"progress"`
	Selected string              `json:"selected"`
}

type Store struct {
	mu    sync.Mutex
	path  string
	state State
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "biblioteca.json")}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.state = State{Version: 1, Editions: []editions.Edition{}, Progress: make(map[string]Progress)}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.state); err != nil {
		return nil, fmt.Errorf("leer biblioteca.json: %w", err)
	}
	if s.state.Version != 1 {
		return nil, fmt.Errorf("versión de biblioteca desconocida: %d", s.state.Version)
	}
	if s.state.Progress == nil {
		s.state.Progress = make(map[string]Progress)
	}
	return s, nil
}

func (s State) clone() State {
	s.Editions = slices.Clone(s.Editions)
	s.Progress = maps.Clone(s.Progress)
	return s
}

func (s *Store) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.clone()
}

// update publishes the new in-memory state only after the replacement file is committed.
func (s *Store) update(change func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state.clone()
	if err := change(&next); err != nil {
		return err
	}
	if err := jsonfile.ReplaceSync(s.path, next); err != nil {
		return err
	}
	s.state = next
	return nil
}

func (s *Store) Import(e editions.Edition) error {
	return s.update(func(st *State) error {
		i := slices.IndexFunc(st.Editions, func(old editions.Edition) bool { return old.ID == e.ID })
		if i >= 0 {
			st.Editions[i] = e
		} else {
			st.Editions = append(st.Editions, e)
		}
		st.Selected = e.ID
		return nil
	})
}

var ErrEdition = errors.New("edición desconocida")
var ErrProgress = errors.New("posición de reproducción no válida")

func (s *Store) Select(id string) error {
	return s.update(func(st *State) error {
		if !slices.ContainsFunc(st.Editions, func(e editions.Edition) bool { return e.ID == id }) {
			return ErrEdition
		}
		st.Selected = id
		return nil
	})
}

func (s *Store) SavePosition(id string, p Progress) error {
	if math.IsNaN(p.Seconds) || math.IsNaN(p.Duration) || math.IsInf(p.Seconds, 0) || math.IsInf(p.Duration, 0) ||
		p.Seconds < 0 || p.Duration <= 0 || p.Seconds > p.Duration+1 || p.Updated <= 0 {
		return ErrProgress
	}
	return s.update(func(st *State) error {
		if !slices.ContainsFunc(st.Editions, func(e editions.Edition) bool { return e.ID == id && e.Host.Kind == "mega" }) {
			return ErrEdition
		}
		if st.Progress[id].Updated <= p.Updated {
			st.Progress[id] = p
		}
		return nil
	})
}
