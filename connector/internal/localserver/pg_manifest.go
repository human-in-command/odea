package localserver

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"strings"
)

type pgManifestSource struct {
	Version      string `json:"version"`
	SourceURL    string `json:"source_url"`
	SourceSHA256 string `json:"source_sha256"`
}

type PostgresManifest struct {
	Format      int                      `json:"format"`
	Kind        string                   `json:"kind"`
	ReleaseTag  string                   `json:"release_tag"`
	PublishedAt string                   `json:"published_at"`
	Signing     ManifestSigning          `json:"signing"`
	PostgreSQL  pgManifestSource         `json:"postgresql"`
	Artifacts   map[string]ArtifactEntry `json:"artifacts"`
}

func VerifyPostgresManifest(manifestBytes []byte, sigText string, trustedKeys map[string]ed25519.PublicKey, expectTag, target, expectFilename, expectSHA256 string) (PostgresManifest, ArtifactEntry, error) {
	if _, _, err := verifyDetachedManifestSignature(manifestBytes, sigText, trustedKeys); err != nil {
		return PostgresManifest{}, ArtifactEntry{}, err
	}
	var manifest PostgresManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return PostgresManifest{}, ArtifactEntry{}, fmt.Errorf("decode postgresql manifest: %w", err)
	}
	if manifest.Format != manifestFormatV1 {
		return PostgresManifest{}, ArtifactEntry{}, fmt.Errorf("unsupported postgresql manifest format %d", manifest.Format)
	}
	if manifest.Kind != "postgresql" {
		return PostgresManifest{}, ArtifactEntry{}, fmt.Errorf("unexpected manifest kind %q (expected postgresql)", manifest.Kind)
	}
	if expectTag != "" && manifest.ReleaseTag != expectTag {
		return PostgresManifest{}, ArtifactEntry{}, fmt.Errorf("postgresql release tag mismatch: got %q, want %q", manifest.ReleaseTag, expectTag)
	}
	if manifest.PostgreSQL.Version == "" || !strings.HasPrefix(manifest.ReleaseTag, "postgresql-"+manifest.PostgreSQL.Version+"-") {
		return PostgresManifest{}, ArtifactEntry{}, fmt.Errorf("inconsistent postgresql tag %q and version %q", manifest.ReleaseTag, manifest.PostgreSQL.Version)
	}
	entry, ok := manifest.Artifacts[target]
	if !ok {
		return PostgresManifest{}, ArtifactEntry{}, fmt.Errorf("postgresql release %s missing target %s", manifest.ReleaseTag, target)
	}
	if err := validateArtifactEntry("artifacts", target, entry); err != nil {
		return PostgresManifest{}, ArtifactEntry{}, err
	}
	if expectFilename != "" && entry.Filename != expectFilename {
		return PostgresManifest{}, ArtifactEntry{}, fmt.Errorf("postgresql archive filename mismatch: got %q, want %q", entry.Filename, expectFilename)
	}
	if expectSHA256 != "" && entry.SHA256 != expectSHA256 {
		return PostgresManifest{}, ArtifactEntry{}, fmt.Errorf("postgresql archive sha256 does not match pinned release manifest")
	}
	return manifest, entry, nil
}
