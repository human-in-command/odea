//go:build !windows

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func odeaPublishToolPath(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	for {
		candidate := filepath.Join(dir, "tools", "odea-publish")
		if _, statErr := os.Stat(candidate); statErr == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("cannot locate tools/odea-publish from working directory")
		}
		dir = parent
	}
}

func TestVerifyPythonOdeaPublishManifest(t *testing.T) {
	t.Parallel()
	toolPath := odeaPublishToolPath(t)
	workDir := t.TempDir()
	keyPath := filepath.Join(workDir, "ed25519.pem")
	fromDir := filepath.Join(workDir, "dist")
	destDir := filepath.Join(workDir, "published")
	if err := os.MkdirAll(fromDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fromDir, "odea-linux-amd64"), []byte("python-signed-binary"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if out, err := exec.Command("python3", toolPath, "--key", keyPath, "create-key").CombinedOutput(); err != nil {
		t.Fatalf("odea-publish create-key: %v\n%s", err, string(out))
	}
	if out, err := exec.Command("python3", toolPath, "--key", keyPath, "--dest", destDir, "publish", "1.6.0", "--from-dir", fromDir).CombinedOutput(); err != nil {
		t.Fatalf("odea-publish publish: %v\n%s", err, string(out))
	}

	verifyPublishedDirWithConnector(t, destDir)
}
