// Package preferences stores the user's application settings.
package preferences

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/adelylria/animenow/backend/jsonfile"
)

type Locale string

const (
	Spanish Locale = "es"
	Catalan Locale = "ca"

	MaxBytes = 1024
)

var errInvalidPreferences = errors.New("invalid preferences")

type Settings struct {
	Locale Locale `json:"locale"`
}

func (s Settings) valid() bool {
	return s.Locale == Spanish || s.Locale == Catalan
}

type Store struct {
	mu   sync.Mutex
	path string
	data Settings
}

// Open loads persisted settings, defaulting to Spanish when the file is absent or invalid.
func Open(path string) *Store {
	store := &Store{path: path, data: Settings{Locale: Spanish}}
	if path == "" {
		return store
	}
	file, err := os.Open(path)
	if err != nil {
		return store
	}
	defer file.Close()
	if data, err := Decode(io.LimitReader(file, MaxBytes)); err == nil {
		store.data = data
	}
	return store
}

// Decode reads a single JSON settings object and validates its locale.
func Decode(r io.Reader) (Settings, error) {
	var data Settings
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&data) != nil || !data.valid() || decoder.Decode(new(any)) != io.EOF {
		return Settings{}, errInvalidPreferences
	}
	return data, nil
}

func (s *Store) Snapshot() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data
}

// Update publishes the new settings only after they have been saved.
func (s *Store) Update(data Settings) error {
	if !data.valid() {
		return errInvalidPreferences
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == data {
		return nil
	}
	if s.path == "" {
		return errors.New("missing preferences directory")
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	if err := jsonfile.Replace(s.path, data); err != nil {
		return err
	}
	s.data = data
	return nil
}
