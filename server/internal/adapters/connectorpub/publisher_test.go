package connectorpub_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	"odea/server/internal/adapters/connectorpub"
	authapi "odea/server/internal/adapters/httpapi/auth"
)

func writeFakeBinaries(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatalf("WriteFile(%s): %v", name, err)
		}
	}
}

func TestCreateKeyAndPublishVerifyRoundTrip(t *testing.T) {
	t.Parallel()
	workDir := t.TempDir()
	keyPath := filepath.Join(workDir, "keys", "ed25519.pem")
	fromDir := filepath.Join(workDir, "dist")
	destDir := filepath.Join(workDir, "published")
	if err := os.MkdirAll(fromDir, 0o755); err != nil {
		t.Fatalf("MkdirAll fromDir: %v", err)
	}
	writeFakeBinaries(t, fromDir, map[string][]byte{
		"odea-linux-amd64":       []byte("linux-connector-binary-bytes"),
		"odea-darwin-arm64":      []byte("darwin-connector-binary-bytes"),
		"odea-windows-amd64.exe": []byte("windows-connector-binary-bytes"),
	})

	created, err := connectorpub.CreateKey(keyPath)
	if err != nil {
		t.Fatalf("CreateKey: %v", err)
	}
	if _, err := connectorpub.CreateKey(keyPath); err == nil {
		t.Fatal("CreateKey must refuse to overwrite an existing key")
	}

	loaded, err := connectorpub.PublicKeyFromFile(keyPath)
	if err != nil {
		t.Fatalf("PublicKeyFromFile: %v", err)
	}
	if loaded != created {
		t.Fatalf("PublicKeyFromFile = %+v, want %+v", loaded, created)
	}

	fixedTime := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	manifest, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version:  "1.6.0",
		KeyPath:  keyPath,
		DestDir:  destDir,
		FromDir:  fromDir,
		Machines: []string{"host-alpha", "host-beta", "host-alpha"},
		Now:      fixedTime,
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if manifest.Format != 1 || manifest.Version != "1.6.0" || manifest.KeyID != created.KeyID || manifest.PublicKey != created.PublicKeyBase64 {
		t.Fatalf("unexpected manifest header: %+v", manifest)
	}
	if manifest.PublishedAt != "2027-01-02T10:00:00Z" || len(manifest.Targets) != 3 || len(manifest.Machines) != 2 {
		t.Fatalf("unexpected manifest body: %+v", manifest)
	}

	if err := connectorpub.Verify(destDir, "1.6.0", keyPath, ""); err != nil {
		t.Fatalf("Verify with key path: %v", err)
	}
	if err := connectorpub.Verify(destDir, "1.6.0", "", created.PublicKeyBase64); err != nil {
		t.Fatalf("Verify with public key: %v", err)
	}

	parsed, err := authapi.ReadOnboardingManifestFromDir(destDir)
	if err != nil || parsed == nil {
		t.Fatalf("ReadOnboardingManifestFromDir = (%+v, %v)", parsed, err)
	}
	if parsed.Version != "1.6.0" || parsed.KeyID != created.KeyID || parsed.PublicKey != created.PublicKeyBase64 || len(parsed.Targets) != 3 {
		t.Fatalf("onboarding manifest mismatch: %+v", parsed)
	}
}

func TestPublishRefusalsAndTamperDetection(t *testing.T) {
	t.Parallel()
	workDir := t.TempDir()
	keyPath := filepath.Join(workDir, "ed25519.pem")
	otherKeyPath := filepath.Join(workDir, "other.pem")
	fromFull := filepath.Join(workDir, "dist-full")
	fromPartial := filepath.Join(workDir, "dist-partial")
	destDir := filepath.Join(workDir, "published")
	for _, dir := range []string{fromFull, fromPartial} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	writeFakeBinaries(t, fromFull, map[string][]byte{
		"odea-linux-amd64":       []byte("linux-v1"),
		"odea-windows-amd64.exe": []byte("windows-v1"),
	})
	writeFakeBinaries(t, fromPartial, map[string][]byte{
		"odea-linux-amd64": []byte("linux-v2"),
	})

	if _, err := connectorpub.CreateKey(keyPath); err != nil {
		t.Fatalf("CreateKey: %v", err)
	}
	otherInfo, err := connectorpub.CreateKey(otherKeyPath)
	if err != nil {
		t.Fatalf("CreateKey other: %v", err)
	}

	if _, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version: "1.6.0", KeyPath: keyPath, DestDir: destDir, FromDir: fromFull,
	}); err != nil {
		t.Fatalf("Publish 1.6.0: %v", err)
	}

	if _, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version: "1.6.0", KeyPath: keyPath, DestDir: destDir, FromDir: fromFull,
	}); err == nil {
		t.Fatal("Publish must refuse overwriting existing version")
	}

	if _, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version: "1.6.1", KeyPath: keyPath, DestDir: destDir, FromDir: fromPartial,
	}); err == nil {
		t.Fatal("Publish must refuse dropping targets without Partial=true")
	}

	if _, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version: "1.6.1", KeyPath: keyPath, DestDir: destDir, FromDir: fromPartial, Partial: true, NotCurrent: true,
	}); err != nil {
		t.Fatalf("Publish 1.6.1 partial not-current: %v", err)
	}
	served, err := connectorpub.LoadManifestFile(filepath.Join(destDir, connectorpub.ManifestFilename))
	if err != nil || served.Version != "1.6.0" {
		t.Fatalf("served manifest changed despite NotCurrent: (%+v, %v)", served, err)
	}

	if err := connectorpub.Verify(destDir, "1.6.0", "", otherInfo.PublicKeyBase64); err == nil {
		t.Fatal("Verify must reject mismatched public key")
	}

	binPath := filepath.Join(destDir, "1.6.0", "odea-linux-amd64")
	if err := os.WriteFile(binPath, []byte("tampered-binary"), 0o644); err != nil {
		t.Fatalf("tamper binary: %v", err)
	}
	if err := connectorpub.Verify(destDir, "1.6.0", keyPath, ""); err == nil {
		t.Fatal("Verify must reject tampered binary")
	}

	if _, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version: "../escape", KeyPath: keyPath, DestDir: destDir, FromDir: fromFull,
	}); err == nil {
		t.Fatal("Publish must refuse traversal version")
	}
	if _, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version: "1.6.2", KeyPath: keyPath, DestDir: destDir, FromDir: fromFull, Machines: []string{"Bad_Host"},
	}); err == nil {
		t.Fatal("Publish must refuse invalid machine name")
	}
}

func TestDeterministicVectorMatchesConnectorFormat(t *testing.T) {
	t.Parallel()
	seed := make([]byte, ed25519.SeedSize)
	for idx := range seed {
		seed[idx] = byte(idx + 1)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)

	pkcs8, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey: %v", err)
	}
	workDir := t.TempDir()
	keyPath := filepath.Join(workDir, "vector.pem")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}), 0o600); err != nil {
		t.Fatalf("WriteFile key: %v", err)
	}
	fromDir := filepath.Join(workDir, "dist")
	destDir := filepath.Join(workDir, "pub")
	if err := os.MkdirAll(fromDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	payload := []byte("odea-cross-compat-binary-v1")
	writeFakeBinaries(t, fromDir, map[string][]byte{"odea-linux-amd64": payload})

	manifest, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version: "1.6.0",
		KeyPath: keyPath,
		DestDir: destDir,
		FromDir: fromDir,
		Now:     time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Publish vector: %v", err)
	}

	sum := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sum[:])
	wantMsg := []byte("agora-poste\n1.6.0\nlinux-amd64\n" + wantSHA + "\n")
	wantSig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, wantMsg))
	entry := manifest.Targets["linux-amd64"]

	if manifest.KeyID != connectorpub.KeyID(pub) {
		t.Fatalf("KeyID = %q, want %q", manifest.KeyID, connectorpub.KeyID(pub))
	}
	if entry.SHA256 != wantSHA || entry.Signature != wantSig || entry.File != "odea-linux-amd64" {
		t.Fatalf("vector target entry mismatch: %+v", entry)
	}
}

func TestValidationHelpers(t *testing.T) {
	t.Parallel()
	for _, valid := range []string{"0.1.0", "1.6.0", "1.6.0-rc.1", "10.20.30-alpha.2"} {
		if !connectorpub.IsValidVersion(valid) {
			t.Errorf("IsValidVersion(%q) = false, want true", valid)
		}
	}
	for _, invalid := range []string{"", "1.6", "v1.6.0", "1.6.0-", "1.6.0-rc_1", "../1.0.0"} {
		if connectorpub.IsValidVersion(invalid) {
			t.Errorf("IsValidVersion(%q) = true, want false", invalid)
		}
	}
	if connectorpub.TargetFilename("windows-amd64") != "odea-windows-amd64.exe" {
		t.Fatal("windows target filename mismatch")
	}
	if connectorpub.LegacyTargetFilename("linux-amd64") != "agora-linux-amd64" {
		t.Fatal("legacy target filename mismatch")
	}
}

func TestValidateManifestRefusesEmptyMachinesAndShortSignature(t *testing.T) {
	t.Parallel()
	validSig := base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	validSHA := hex.EncodeToString(make([]byte, sha256.Size))

	baseManifest := connectorpub.Manifest{
		Format:      connectorpub.ManifestFormat,
		Version:     "1.6.0",
		PublishedAt: "2027-01-02T00:00:00Z",
		KeyID:       "0123456789abcdef",
		Targets: map[string]connectorpub.TargetEntry{
			"linux-amd64": {
				File:      "odea-linux-amd64",
				SHA256:    validSHA,
				Size:      128,
				Signature: validSig,
			},
		},
	}
	if err := connectorpub.ValidateManifest(baseManifest); err != nil {
		t.Fatalf("valid manifest refused: %v", err)
	}

	emptyMachines := baseManifest
	emptyMachines.Machines = []string{}
	if err := connectorpub.ValidateManifest(emptyMachines); err == nil {
		t.Fatal("ValidateManifest must refuse empty non-nil machines list")
	}

	shortSig := baseManifest
	shortSig.Targets = map[string]connectorpub.TargetEntry{
		"linux-amd64": {
			File:      "odea-linux-amd64",
			SHA256:    validSHA,
			Size:      128,
			Signature: "AAAA",
		},
	}
	if err := connectorpub.ValidateManifest(shortSig); err == nil {
		t.Fatal("ValidateManifest must refuse signature shorter than 64 bytes")
	}
}

func TestValidateManifestAndVerifyRefuseMismatchedPublicKey(t *testing.T) {
	t.Parallel()
	workDir := t.TempDir()
	keyPath := filepath.Join(workDir, "signing.pem")
	otherKeyPath := filepath.Join(workDir, "other.pem")
	keyInfo, err := connectorpub.CreateKey(keyPath)
	if err != nil {
		t.Fatalf("CreateKey: %v", err)
	}
	otherInfo, err := connectorpub.CreateKey(otherKeyPath)
	if err != nil {
		t.Fatalf("CreateKey other: %v", err)
	}

	distDir := filepath.Join(workDir, "dist")
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		t.Fatalf("MkdirAll dist: %v", err)
	}
	writeFakeBinaries(t, distDir, map[string][]byte{
		"odea-linux-amd64": []byte("linux-binary-payload"),
	})

	destDir := filepath.Join(workDir, "published")
	manifest, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version: "1.6.0",
		KeyPath: keyPath,
		DestDir: destDir,
		FromDir: distDir,
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if manifest.KeyID != keyInfo.KeyID || manifest.PublicKey != keyInfo.PublicKeyBase64 {
		t.Fatalf("unexpected manifest key fields: %+v", manifest)
	}

	tampered := manifest
	tampered.PublicKey = otherInfo.PublicKeyBase64
	if err := connectorpub.ValidateManifest(tampered); err == nil {
		t.Fatal("ValidateManifest must refuse manifest whose cle_publique does not match cle")
	}

	rawTampered, err := json.MarshalIndent(tampered, "", " ")
	if err != nil {
		t.Fatalf("MarshalIndent tampered: %v", err)
	}
	manifestPath := filepath.Join(destDir, "1.6.0", connectorpub.ManifestFilename)
	if err := os.WriteFile(manifestPath, append(rawTampered, '\n'), 0o644); err != nil {
		t.Fatalf("WriteFile tampered manifest: %v", err)
	}
	if err := connectorpub.Verify(destDir, "1.6.0", keyPath, ""); err == nil {
		t.Fatal("Verify must refuse manifest with tampered cle_publique")
	}
	if err := connectorpub.Verify(destDir, "1.6.0", "", keyInfo.PublicKeyBase64); err == nil {
		t.Fatal("Verify with explicit public key must refuse manifest with tampered cle_publique")
	}
}
