//go:build !windows

package cursor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStaleMCPSymlinkUntouched(t *testing.T) {
	folder := t.TempDir()
	target := filepath.Join(t.TempDir(), "real.json")
	if err := os.WriteFile(target, []byte(markedDoc), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(folder, ".cursor")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "mcp.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := staleAgent(t.TempDir()).prepareMCP(folder); err != nil {
		t.Fatal(err)
	}
	if !exists(link) || !exists(target) {
		t.Fatal("a symlink and its target must stay")
	}
}
