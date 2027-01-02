package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublishConnectorSubcommand(t *testing.T) {
	t.Parallel()
	workDir := t.TempDir()
	keyPath := filepath.Join(workDir, "ed25519.pem")
	fromDir := filepath.Join(workDir, "dist")
	destDir := filepath.Join(workDir, "dest")
	if err := os.MkdirAll(fromDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fromDir, "odea-linux-amd64"), []byte("cli-binary"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	env := func(key string) string {
		if key == "ODEA_BINARIES_DIR" {
			return destDir
		}
		return ""
	}

	var outBuf, errBuf bytes.Buffer
	code := runPublishConnector([]string{"create-key", "--key", keyPath}, env, &outBuf, &errBuf)
	if code != publishConnectorDone {
		t.Fatalf("create-key code = %d, stderr = %s", code, errBuf.String())
	}
	if strings.Contains(outBuf.String(), "PRIVATE KEY") || strings.Contains(errBuf.String(), "PRIVATE KEY") {
		t.Fatal("create-key must never print private key material")
	}

	outBuf.Reset()
	errBuf.Reset()
	code = runPublishConnector([]string{"public-key", "--key", keyPath}, env, &outBuf, &errBuf)
	if code != publishConnectorDone || !strings.Contains(outBuf.String(), "public key:") {
		t.Fatalf("public-key code = %d, stdout = %s, stderr = %s", code, outBuf.String(), errBuf.String())
	}

	outBuf.Reset()
	errBuf.Reset()
	code = runPublishConnector([]string{"publish", "1.6.0", "--key", keyPath, "--from-dir", fromDir}, env, &outBuf, &errBuf)
	if code != publishConnectorDone {
		t.Fatalf("publish code = %d, stderr = %s", code, errBuf.String())
	}

	outBuf.Reset()
	errBuf.Reset()
	code = runPublishConnector([]string{"verify", "1.6.0", "--key", keyPath}, env, &outBuf, &errBuf)
	if code != publishConnectorDone {
		t.Fatalf("verify code = %d, stderr = %s", code, errBuf.String())
	}

	outBuf.Reset()
	errBuf.Reset()
	code = runPublishConnector([]string{"publish", "1.6.0", "--key", keyPath, "--from-dir", fromDir}, env, &outBuf, &errBuf)
	if code != publishConnectorFailed {
		t.Fatalf("duplicate publish code = %d, want %d", code, publishConnectorFailed)
	}

	outBuf.Reset()
	errBuf.Reset()
	if bad := runPublishConnector(nil, env, &outBuf, &errBuf); bad != publishConnectorBadConfig {
		t.Fatalf("empty args code = %d, want %d", bad, publishConnectorBadConfig)
	}
	if bad := runPublishConnector([]string{"unknown"}, env, &outBuf, &errBuf); bad != publishConnectorBadConfig {
		t.Fatalf("unknown action code = %d, want %d", bad, publishConnectorBadConfig)
	}
}
