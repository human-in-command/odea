package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type publishedManifestFile struct {
	Format    int                              `json:"format"`
	Version   string                           `json:"version"`
	KeyID     string                           `json:"cle"`
	PublicKey string                           `json:"cle_publique"`
	Targets   map[string]publishedTargetRecord `json:"cibles"`
}

type publishedTargetRecord struct {
	File      string `json:"fichier"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"taille"`
	Signature string `json:"signature"`
}

func TestVerifyDeterministicPublisherVector(t *testing.T) {
	t.Parallel()
	seed := make([]byte, ed25519.SeedSize)
	for idx := range seed {
		seed[idx] = byte(idx + 1)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	pubB64 := base64.StdEncoding.EncodeToString(pub)

	payload := []byte("odea-cross-compat-binary-v1")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte("agora-poste\n1.6.0\nlinux-amd64\n"+digest+"\n")))

	parsedPub, err := ParsePublicKey(pubB64)
	if err != nil {
		t.Fatalf("ParsePublicKey: %v", err)
	}
	keys := map[string]ed25519.PublicKey{KeyID(parsedPub): parsedPub}
	if err := VerifySignature(keys, KeyID(parsedPub), "1.6.0", "linux-amd64", digest, sig); err != nil {
		t.Fatalf("VerifySignature rejected deterministic vector: %v", err)
	}

	tamperedSum := sha256.Sum256([]byte("tampered-binary"))
	if err := VerifySignature(keys, KeyID(parsedPub), "1.6.0", "linux-amd64", hex.EncodeToString(tamperedSum[:]), sig); err == nil {
		t.Fatal("VerifySignature accepted tampered binary digest")
	}

	otherPub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("GenerateKey other: %v", err)
	}
	otherKeys := map[string]ed25519.PublicKey{KeyID(otherPub): otherPub}
	if err := VerifySignature(otherKeys, KeyID(parsedPub), "1.6.0", "linux-amd64", digest, sig); err == nil {
		t.Fatal("VerifySignature accepted mismatched key")
	}
}

func TestVerifyPublishedManifest(t *testing.T) {
	t.Parallel()
	destDir := os.Getenv("ODEA_TEST_PUBLISHED_MANIFEST")
	if destDir == "" {
		destDir = writeSyntheticPublishedDir(t)
	}
	verifyPublishedDirWithConnector(t, destDir)
}

func writeSyntheticPublishedDir(t *testing.T) string {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	destDir := t.TempDir()
	verDir := filepath.Join(destDir, "1.6.0")
	if err := os.MkdirAll(verDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	payload := []byte("synthetic-connector-binary")
	if err := os.WriteFile(filepath.Join(verDir, "odea-linux-amd64"), payload, 0o644); err != nil {
		t.Fatalf("WriteFile binary: %v", err)
	}
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, SignedMessage("1.6.0", "linux-amd64", digest)))
	doc := publishedManifestFile{
		Format:    1,
		Version:   "1.6.0",
		KeyID:     KeyID(pub),
		PublicKey: base64.StdEncoding.EncodeToString(pub),
		Targets: map[string]publishedTargetRecord{
			"linux-amd64": {
				File:      "odea-linux-amd64",
				SHA256:    digest,
				Size:      int64(len(payload)),
				Signature: sig,
			},
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(destDir, "manifeste.json"), raw, 0o644); err != nil {
		t.Fatalf("WriteFile manifest: %v", err)
	}
	return destDir
}

func verifyPublishedDirWithConnector(t *testing.T, destDir string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(destDir, "manifeste.json"))
	if err != nil {
		t.Fatalf("ReadFile manifeste.json: %v", err)
	}
	var doc publishedManifestFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("Unmarshal manifeste.json: %v", err)
	}
	if doc.Format != 1 || doc.Version == "" || doc.PublicKey == "" || len(doc.Targets) == 0 {
		t.Fatalf("invalid manifeste.json: %+v", doc)
	}
	pub, err := ParsePublicKey(doc.PublicKey)
	if err != nil {
		t.Fatalf("ParsePublicKey: %v", err)
	}
	if KeyID(pub) != doc.KeyID {
		t.Fatalf("KeyID mismatch: manifest=%q derived=%q", doc.KeyID, KeyID(pub))
	}
	keys := map[string]ed25519.PublicKey{doc.KeyID: pub}
	otherPub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("GenerateKey other: %v", err)
	}
	otherKeys := map[string]ed25519.PublicKey{KeyID(otherPub): otherPub}

	for target, entry := range doc.Targets {
		binBytes, err := os.ReadFile(filepath.Join(destDir, doc.Version, entry.File))
		if err != nil {
			t.Fatalf("ReadFile %s: %v", entry.File, err)
		}
		sum := sha256.Sum256(binBytes)
		actualSHA := hex.EncodeToString(sum[:])
		if actualSHA != entry.SHA256 || int64(len(binBytes)) != entry.Size {
			t.Fatalf("target %s file mismatch: sha=%s size=%d", target, actualSHA, len(binBytes))
		}
		if err := VerifySignature(keys, doc.KeyID, doc.Version, target, actualSHA, entry.Signature); err != nil {
			t.Fatalf("VerifySignature(%s) failed: %v", target, err)
		}
		tamperedSum := sha256.Sum256(append(binBytes, 0xFF))
		if err := VerifySignature(keys, doc.KeyID, doc.Version, target, hex.EncodeToString(tamperedSum[:]), entry.Signature); err == nil {
			t.Fatalf("VerifySignature(%s) accepted tampered binary digest", target)
		}
		if err := VerifySignature(otherKeys, doc.KeyID, doc.Version, target, actualSHA, entry.Signature); err == nil {
			t.Fatalf("VerifySignature(%s) accepted mismatched key", target)
		}
		if err := VerifySignature(keys, doc.KeyID, doc.Version, target, actualSHA, "AAAA"); err == nil {
			t.Fatalf("VerifySignature(%s) accepted invalid signature", target)
		}
	}
}
