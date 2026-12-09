package jsonfile_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/adelylria/animenow/backend/jsonfile"
)

func TestReplaceCreatesAndOverwrites(t *testing.T) {
	for _, writer := range []struct {
		name    string
		replace func(string, any) error
	}{
		{"replace", jsonfile.Replace},
		{"sync", jsonfile.ReplaceSync},
	} {
		t.Run(writer.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "preferences.json")
			for _, locale := range []string{"es-ES", "ca"} {
				if err := writer.replace(path, map[string]string{"locale": locale}); err != nil {
					t.Fatal(err)
				}
				assertSavedLocale(t, path, locale)
			}
			assertOnlyEntry(t, dir, filepath.Base(path))
		})
	}
}

func assertSavedLocale(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]string
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved["locale"] != want {
		t.Fatalf("saved locale %q, want %q", saved["locale"], want)
	}
}

func TestReplaceKeepsOriginalOnEncodingError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "preferences.json")
	const original = `{"locale":"es"}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := jsonfile.Replace(path, make(chan int)); err == nil {
		t.Fatal("expected encoding error")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != original {
		t.Fatalf("original file changed to %q", data)
	}
	assertOnlyEntry(t, dir, filepath.Base(path))
}

func TestReplaceKeepsOriginalOnRenameError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "preferences.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(path, "keep")
	const original = "original data"
	if err := os.WriteFile(child, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := jsonfile.Replace(path, map[string]string{"locale": "ca"}); err == nil {
		t.Fatal("expected rename error when replacing a directory")
	}
	data, err := os.ReadFile(child)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != original {
		t.Fatalf("original directory contents changed to %q", data)
	}
	assertOnlyEntry(t, dir, filepath.Base(path))
}

func assertOnlyEntry(t *testing.T, dir, name string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != name {
		t.Fatalf("expected only %q, found %v", name, entries)
	}
}
