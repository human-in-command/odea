package localserver

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func makeSignedManifestFixture(t *testing.T, priv ed25519.PrivateKey, pub ed25519.PublicKey, obj any) ([]byte, string) {
	t.Helper()
	raw, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	raw = append(raw, '\n')
	payload := append([]byte(nil), []byte(ReleaseSignatureDomain)...)
	payload = append(payload, raw...)
	sig := ed25519.Sign(priv, payload)
	return raw, base64.StdEncoding.EncodeToString(sig) + "\n"
}

func TestVerifyReleaseAndPostgresManifests(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	kid := KeyID(pub)
	trusted := map[string]ed25519.PublicKey{kid: pub}

	bundleSHA := strings.Repeat("a", 64)
	pgSHA := strings.Repeat("b", 64)

	relDoc := ReleaseManifest{
		Format:      1,
		Kind:        "odea-release",
		Version:     "1.6.0",
		ReleaseTag:  "v1.6.0",
		PublishedAt: "2027-01-02T12:00:00Z",
		Signing:     ManifestSigning{Algorithm: "ed25519", KeyID: kid, PublicKey: pubB64},
		ServerBundles: map[string]ArtifactEntry{
			"linux-amd64": {Filename: "odea-server-1.6.0-linux-amd64.tar.gz", SHA256: bundleSHA, Size: 1024},
		},
		PostgreSQL: releasePostgresSection{
			Version:    "17.12",
			ReleaseTag: "postgresql-17.12-1",
			Targets: map[string]releasePostgresTarget{
				"linux-amd64": {Filename: "odea-pg-17.12-linux-amd64.tar.gz", SHA256: pgSHA},
			},
		},
	}
	relBytes, relSig := makeSignedManifestFixture(t, priv, pub, relDoc)

	verifiedRel, err := VerifyReleaseManifest(relBytes, relSig, trusted, "v1.6.0")
	if err != nil {
		t.Fatalf("VerifyReleaseManifest valid: %v", err)
	}
	bundle, pgFilename, wantPGSHA, err := verifiedRel.TargetArtifacts("linux-amd64")
	if err != nil || bundle.SHA256 != bundleSHA || wantPGSHA != pgSHA {
		t.Fatalf("TargetArtifacts = (%+v, %q, %q, %v)", bundle, pgFilename, wantPGSHA, err)
	}

	if _, err := VerifyReleaseManifest(relBytes, relSig, nil, "v1.6.0"); err == nil {
		t.Fatal("expected fail-closed refusal when trusted keys map is empty")
	}
	if _, err := ParseTrustedPublicKeys([]string{"", " , "}); err == nil {
		t.Fatal("expected an empty key list to fail closed")
	}
	shipped, err := DefaultTrustedPublicKeys()
	if err != nil || len(shipped) != 1 || shipped["7529e1c251589eaa"] == nil {
		t.Fatalf("shipped release keys = (%v, %v), want only 7529e1c251589eaa", shipped, err)
	}
	if _, err := VerifyReleaseManifest(relBytes, relSig, shipped, "v1.6.0"); err == nil || !strings.Contains(err.Error(), "untrusted release signing key_id") {
		t.Fatalf("a manifest signed by another key passed the shipped key: %v", err)
	}

	tampered := bytes.Replace(relBytes, []byte("1.6.0"), []byte("1.6.1"), 1)
	if _, err := VerifyReleaseManifest(tampered, relSig, trusted, ""); err == nil {
		t.Fatal("expected signature refusal on tampered manifest bytes")
	}

	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	untrusted := map[string]ed25519.PublicKey{KeyID(otherPub): otherPub}
	if _, err := VerifyReleaseManifest(relBytes, relSig, untrusted, "v1.6.0"); err == nil {
		t.Fatal("expected refusal for untrusted key_id")
	}

	pgDoc := PostgresManifest{
		Format:      1,
		Kind:        "postgresql",
		ReleaseTag:  "postgresql-17.12-1",
		PublishedAt: "2027-01-02T12:00:00Z",
		Signing:     ManifestSigning{Algorithm: "ed25519", KeyID: kid, PublicKey: pubB64},
		PostgreSQL:  pgManifestSource{Version: "17.12", SourceURL: "https://ftp.postgresql.org/pub/source/v17.12/postgresql-17.12.tar.bz2", SourceSHA256: strings.Repeat("c", 64)},
		Artifacts: map[string]ArtifactEntry{
			"linux-amd64": {Filename: pgFilename, SHA256: pgSHA, Size: 2048},
		},
	}
	pgBytes, pgSig := makeSignedManifestFixture(t, priv, pub, pgDoc)

	if _, pgEntry, err := VerifyPostgresManifest(pgBytes, pgSig, trusted, "postgresql-17.12-1", "linux-amd64", pgFilename, pgSHA); err != nil || pgEntry.Size != 2048 {
		t.Fatalf("VerifyPostgresManifest valid: entry=%+v err=%v", pgEntry, err)
	}
	if _, _, err := VerifyPostgresManifest(pgBytes, pgSig, trusted, "postgresql-17.12-1", "linux-amd64", pgFilename, strings.Repeat("f", 64)); err == nil {
		t.Fatal("expected refusal when postgresql sha256 disagrees with pinned release manifest")
	}
}

func TestValidateReleaseURLAndRedirectHardening(t *testing.T) {
	if got, err := ValidateReleaseURL(""); err != nil || got != DefaultReleasesBaseURL {
		t.Fatalf("default URL = (%q, %v)", got, err)
	}
	if _, err := ValidateReleaseURL("http://127.0.0.1:18080/releases"); err != nil {
		t.Fatalf("loopback http must be accepted: %v", err)
	}
	for _, bad := range []string{
		"http://example.com/releases",
		"file:///tmp/releases",
		"https://user:pass@example.com/releases",
		"ftp://example.com/releases",
	} {
		if _, err := ValidateReleaseURL(bad); err == nil {
			t.Fatalf("expected refusal for release URL %q", bad)
		}
	}

	downgradeClient := NewReleaseHTTPClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": []string{"http://127.0.0.1:18080/evil"}},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	}), 0)
	fetcher := ReleaseFetcher{Client: downgradeClient}
	if _, err := fetcher.FetchBounded(context.Background(), "https://example.com/manifest.json", 1024); err == nil || !strings.Contains(err.Error(), "downgrade") {
		t.Fatalf("expected https->http downgrade refusal, got %v", err)
	}

	loopClient := NewReleaseHTTPClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": []string{"https://example.com/next"}},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	}), 0)
	if _, err := (ReleaseFetcher{Client: loopClient}).FetchBounded(context.Background(), "https://example.com/start", 1024); err == nil || !strings.Contains(err.Error(), "redirects") {
		t.Fatalf("expected max redirect refusal, got %v", err)
	}
}

func TestDownloadVerifiedFileChecksBoundsSizeAndDigest(t *testing.T) {
	payload := []byte("verified-archive-content-12345")
	sum := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sum[:])

	client := NewReleaseHTTPClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewReader(payload)),
			Request:    req,
		}, nil
	}), 0)
	fetcher := ReleaseFetcher{Client: client}

	if _, err := fetcher.FetchBounded(context.Background(), "http://127.0.0.1:9999/big", 5); err == nil {
		t.Fatal("expected FetchBounded refusal when body exceeds maxBytes")
	}

	destDir := t.TempDir()
	okPath := filepath.Join(destDir, "ok.tar.gz")
	if err := fetcher.DownloadVerifiedFile(context.Background(), "http://127.0.0.1:9999/ok.tar.gz", okPath, int64(len(payload)), wantSHA); err != nil {
		t.Fatalf("DownloadVerifiedFile valid: %v", err)
	}

	badSizePath := filepath.Join(destDir, "bad-size.tar.gz")
	if err := fetcher.DownloadVerifiedFile(context.Background(), "http://127.0.0.1:9999/ok.tar.gz", badSizePath, int64(len(payload)-1), wantSHA); err == nil {
		t.Fatal("expected refusal on size mismatch")
	}

	badSHAPath := filepath.Join(destDir, "bad-sha.tar.gz")
	if err := fetcher.DownloadVerifiedFile(context.Background(), "http://127.0.0.1:9999/ok.tar.gz", badSHAPath, int64(len(payload)), strings.Repeat("0", 64)); err == nil {
		t.Fatal("expected refusal on sha256 mismatch")
	}
}
