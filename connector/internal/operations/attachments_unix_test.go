//go:build unix

package operations

import (
	"errors"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"os"
	"path/filepath"
	"testing"
)

func TestAttachmentForceRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	realTarget := filepath.Join(dir, "real.txt")
	if err := os.WriteFile(realTarget, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(dir, "link.txt")
	if err := os.Symlink(realTarget, linkPath); err != nil {
		t.Fatal(err)
	}

	_, err := attachmentOperation(t, fakeFilePath("link.txt", "text/plain", "overwritten"),
		A{"thread": grammar.Int64(88), "n": grammar.Int64(12), "to": grammar.Str(linkPath), "force": grammar.Bool(true)})
	var refusal *local.LocalRefusal
	if !errors.As(err, &refusal) || refusal.Code != "ecriture" {
		t.Fatalf("expected ecriture refusal on symlink, got %v", err)
	}
	if got, _ := os.ReadFile(realTarget); string(got) != "untouched" {
		t.Fatalf("symlink target was modified: %q", got)
	}
}
