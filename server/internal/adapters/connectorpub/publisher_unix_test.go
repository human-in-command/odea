//go:build !windows

package connectorpub_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"odea/server/internal/adapters/connectorpub"
	authapi "odea/server/internal/adapters/httpapi/auth"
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

func TestCrossCompatibilityWithPythonOdeaPublish(t *testing.T) {
	t.Parallel()
	toolPath := odeaPublishToolPath(t)
	workDir := t.TempDir()
	distDir := filepath.Join(workDir, "dist")
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		t.Fatalf("MkdirAll dist: %v", err)
	}
	writeFakeBinaries(t, distDir, map[string][]byte{
		"odea-linux-amd64":       []byte("cross-compat-linux-binary"),
		"odea-windows-amd64.exe": []byte("cross-compat-windows-binary"),
	})

	goKey := filepath.Join(workDir, "go-key.pem")
	goKeyInfo, err := connectorpub.CreateKey(goKey)
	if err != nil {
		t.Fatalf("CreateKey (Go): %v", err)
	}
	pyDest := filepath.Join(workDir, "py-dest")
	cmd := exec.Command("python3", toolPath, "--key", goKey, "--dest", pyDest, "publish", "1.6.0", "--from-dir", distDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("odea-publish with Go key failed: %v\n%s", err, string(out))
	}
	if err := connectorpub.Verify(pyDest, "1.6.0", goKey, ""); err != nil {
		t.Fatalf("Go Verify on Python-published manifest failed: %v", err)
	}
	if err := connectorpub.Verify(pyDest, "1.6.0", "", goKeyInfo.PublicKeyBase64); err != nil {
		t.Fatalf("Go Verify (pubkey) on Python-published manifest failed: %v", err)
	}

	pyKey := filepath.Join(workDir, "py-key.pem")
	cmdCreate := exec.Command("python3", toolPath, "--key", pyKey, "create-key")
	if out, err := cmdCreate.CombinedOutput(); err != nil {
		t.Fatalf("odea-publish create-key failed: %v\n%s", err, string(out))
	}
	goDest := filepath.Join(workDir, "go-dest")
	manifest, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version: "1.6.0",
		KeyPath: pyKey,
		DestDir: goDest,
		FromDir: distDir,
	})
	if err != nil {
		t.Fatalf("Go Publish with Python key failed: %v", err)
	}
	cmdVerify := exec.Command("python3", toolPath, "--key", pyKey, "--dest", goDest, "verify", "1.6.0")
	if out, err := cmdVerify.CombinedOutput(); err != nil {
		t.Fatalf("odea-publish verify on Go-published manifest failed: %v\n%s", err, string(out))
	}
	cmdVerifyPub := exec.Command("python3", toolPath, "--dest", goDest, "verify", "1.6.0", "--public-key", manifest.PublicKey)
	if out, err := cmdVerifyPub.CombinedOutput(); err != nil {
		t.Fatalf("odea-publish verify --public-key on Go-published manifest failed: %v\n%s", err, string(out))
	}

	parsed, err := authapi.ReadOnboardingManifestFromDir(goDest)
	if err != nil || parsed == nil || parsed.Version != "1.6.0" || parsed.KeyID != manifest.KeyID {
		t.Fatalf("ReadOnboardingManifestFromDir on Go-published manifest = (%+v, %v)", parsed, err)
	}

	tamperedPath := filepath.Join(goDest, "1.6.0", "odea-linux-amd64")
	if err := os.WriteFile(tamperedPath, []byte("corrupted"), 0o644); err != nil {
		t.Fatalf("tamper binary: %v", err)
	}
	if err := connectorpub.Verify(goDest, "1.6.0", pyKey, ""); err == nil {
		t.Fatal("Go Verify must fail on tampered binary")
	}
	if err := exec.Command("python3", toolPath, "--key", pyKey, "--dest", goDest, "verify", "1.6.0").Run(); err == nil {
		t.Fatal("odea-publish verify must fail on tampered binary")
	}
}
