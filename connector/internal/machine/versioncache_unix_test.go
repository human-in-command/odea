//go:build !windows

package machine

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStampBinaryDetectsSymlinkTargetChange(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	targetA := filepath.Join(dir, "v1-bin")
	targetB := filepath.Join(dir, "v2-bin")
	fixedTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, path := range []string{targetA, targetB} {
		if err := os.WriteFile(path, []byte("same"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, fixedTime, fixedTime); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, "opencode")
	if err := os.Symlink(targetA, link); err != nil {
		t.Fatal(err)
	}
	first, ok := StampBinary(link)
	if !ok {
		t.Fatal("StampBinary(link) failed")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetB, link); err != nil {
		t.Fatal(err)
	}
	second, ok := StampBinary(link)
	if !ok {
		t.Fatal("StampBinary(link) after relink failed")
	}
	if first.Equal(second) {
		t.Fatalf("expected different stamp after symlink switch: first=%+v second=%+v", first, second)
	}
}
