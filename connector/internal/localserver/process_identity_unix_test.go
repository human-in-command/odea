//go:build !windows

package localserver

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSamePathFollowsLinks(t *testing.T) {
	folder := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if !samePath(link, folder, runtime.GOOS) {
		t.Fatal("a linked data folder must be recognised as ours")
	}
}
