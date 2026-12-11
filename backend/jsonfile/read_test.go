package jsonfile_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/adelylria/animenow/backend/jsonfile"
)

func TestReadDecodesFilesUpToTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "counts.json")
	const saved = `{"12":3}`
	if err := os.WriteFile(path, []byte(saved), 0600); err != nil {
		t.Fatal(err)
	}
	var counts map[string]int
	if err := jsonfile.Read(path, int64(len(saved)), &counts); err != nil || counts["12"] != 3 {
		t.Fatalf("Read = %v, %v", counts, err)
	}
	if err := jsonfile.Read(path, int64(len(saved))-1, &counts); !errors.Is(err, jsonfile.ErrTooLarge) {
		t.Errorf("a file over the limit gave %v", err)
	}
}

func TestReadReportsMissingAndDamagedFiles(t *testing.T) {
	dir := t.TempDir()
	var value map[string]int
	if err := jsonfile.Read(filepath.Join(dir, "missing.json"), 64, &value); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file gave %v", err)
	}
	damaged := filepath.Join(dir, "damaged.json")
	if err := os.WriteFile(damaged, []byte(`{"12":`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := jsonfile.Read(damaged, 64, &value); err == nil {
		t.Error("a damaged file was decoded")
	}
	if err := jsonfile.Read(dir, 64, &value); err == nil {
		t.Error("a folder was decoded")
	}
}
