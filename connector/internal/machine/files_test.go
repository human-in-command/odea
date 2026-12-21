package machine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAtomicRejectsEmptyOrDotPath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	for _, bad := range []string{"", "   ", "."} {
		if err := WriteAtomic(bad, []byte("data"), 0o600); err == nil {
			t.Fatalf("WriteAtomic(%q) succeeded, want error", bad)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("WriteAtomic left files behind in working directory: %v", entries)
	}
}

func TestWriteAtomicCleansUpTempOnRenameError(t *testing.T) {
	dir := t.TempDir()
	targetDir := filepath.Join(dir, "existing")
	if err := os.MkdirAll(targetDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "keep"), []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := WriteAtomic(targetDir, []byte("data"), 0o600); err == nil {
		t.Fatal("WriteAtomic over non-empty directory succeeded, want error")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "existing" {
		t.Fatalf("expected only existing directory, got %v", entries)
	}
}
