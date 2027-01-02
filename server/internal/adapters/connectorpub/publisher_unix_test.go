//go:build !windows

package connectorpub_test

import (
	"os"
	"path/filepath"
	"testing"

	"odea/server/internal/adapters/connectorpub"
)

func TestCreateKeyModeAndRefuseLoosePermissions(t *testing.T) {
	t.Parallel()
	keyPath := filepath.Join(t.TempDir(), "sub", "ed25519.pem")
	if _, err := connectorpub.CreateKey(keyPath); err != nil {
		t.Fatalf("CreateKey: %v", err)
	}
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("Stat key: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("key perm = %o, want 600", perm)
	}
	dirInfo, err := os.Stat(filepath.Dir(keyPath))
	if err != nil {
		t.Fatalf("Stat key dir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("key dir perm = %o, want 700", perm)
	}

	if err := os.Chmod(keyPath, 0o644); err != nil {
		t.Fatalf("Chmod 644: %v", err)
	}
	if _, _, err := connectorpub.LoadPrivateKey(keyPath); err == nil {
		t.Fatal("LoadPrivateKey must refuse key readable by group/others")
	}
}

func TestLoadPrivateKeyRefusesSymlink(t *testing.T) {
	t.Parallel()
	workDir := t.TempDir()
	realKey := filepath.Join(workDir, "real.pem")
	if _, err := connectorpub.CreateKey(realKey); err != nil {
		t.Fatalf("CreateKey: %v", err)
	}
	linkKey := filepath.Join(workDir, "link.pem")
	if err := os.Symlink(realKey, linkKey); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	if _, _, err := connectorpub.LoadPrivateKey(linkKey); err == nil {
		t.Fatal("LoadPrivateKey must refuse symlinked key file")
	}
}
