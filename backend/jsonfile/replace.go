// Package jsonfile replaces JSON files using a temporary file in the same directory.
package jsonfile

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Replace writes value as JSON and replaces path once the temporary file is closed.
// The parent directory must already exist.
func Replace(path string, value any) error {
	return replace(path, value, false)
}

// ReplaceSync syncs the temporary file before closing it and replacing path.
// The parent directory must already exist.
func ReplaceSync(path string, value any) error {
	return replace(path, value, true)
}

func replace(path string, value any, sync bool) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".json-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	err = json.NewEncoder(file).Encode(value)
	if err == nil && sync {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
