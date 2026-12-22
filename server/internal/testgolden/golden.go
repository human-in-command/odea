// Package testgolden compares an output to the reference file a test keeps, so
// a refactoring proves it changed nothing. Imported by tests only.
package testgolden

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Assert compares the JSON of got, fields and raw values in their own order,
// with testdata/<name>.json. UPDATE_GOLDEN=1 rewrites the file.
func Assert(t testing.TB, name string, got any) {
	t.Helper()
	b, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatalf("golden %s: %v", name, err)
	}
	b = append(b, '\n')
	path := filepath.Join("testdata", name+".json")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatalf("golden %s: %v", name, err)
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatalf("golden %s: %v", name, err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden %s: %v", name, err)
	}
	if string(b) != string(want) {
		t.Errorf("golden %s differs:\n--- want\n%s--- got\n%s", name, want, b)
	}
}

// Stored returns a stored JSON document with its keys sorted, as two writers of
// the same document are equal once the database holds it.
func Stored(t testing.TB, raw []byte) json.RawMessage {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("stored document %q: %v", raw, err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("stored document: %v", err)
	}
	return b
}
