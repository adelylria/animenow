package jsonfile

import (
	"encoding/json"
	"errors"
	"io"
	"os"
)

// ErrTooLarge reports a file over the size its reader accepts.
var ErrTooLarge = errors.New("JSON file too large")

// Read decodes the JSON file at path into value. A file over maxBytes is
// rejected without being read whole.
func Read(path string, maxBytes int64, value any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > maxBytes {
		return ErrTooLarge
	}
	return json.Unmarshal(data, value)
}
