package claude

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIsApprovedResolvesSymlinkKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(base, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	projects := map[string]projectTrust{
		ProjectKey(realDir): {HasTrustDialogAccepted: true},
	}
	if !IsApproved(linkDir, projects) {
		t.Fatalf("IsApproved(%q) = false, want true via resolved key %q", linkDir, ProjectKey(realDir))
	}
}
