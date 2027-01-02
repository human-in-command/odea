package localserver

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"strings"
)

type releasePostgresTarget struct {
	Filename string `json:"filename"`
	SHA256   string `json:"sha256"`
}

type releasePostgresSection struct {
	Version    string                           `json:"version"`
	ReleaseTag string                           `json:"release_tag"`
	Targets    map[string]releasePostgresTarget `json:"targets"`
}

type ReleaseManifest struct {
	Format        int                      `json:"format"`
	Kind          string                   `json:"kind"`
	Version       string                   `json:"version"`
	ReleaseTag    string                   `json:"release_tag"`
	PublishedAt   string                   `json:"published_at"`
	Signing       ManifestSigning          `json:"signing"`
	Connectors    map[string]ArtifactEntry `json:"connectors"`
	ServerBundles map[string]ArtifactEntry `json:"server_bundles"`
	PostgreSQL    releasePostgresSection   `json:"postgresql"`
}

func VerifyReleaseManifest(manifestBytes []byte, sigText string, trustedKeys map[string]ed25519.PublicKey, expectTag string) (ReleaseManifest, error) {
	if _, _, err := verifyDetachedManifestSignature(manifestBytes, sigText, trustedKeys); err != nil {
		return ReleaseManifest{}, err
	}
	var manifest ReleaseManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return ReleaseManifest{}, fmt.Errorf("decode release manifest: %w", err)
	}
	if manifest.Format != manifestFormatV1 {
		return ReleaseManifest{}, fmt.Errorf("unsupported release manifest format %d", manifest.Format)
	}
	if manifest.Kind != "odea-release" {
		return ReleaseManifest{}, fmt.Errorf("unexpected manifest kind %q (expected odea-release)", manifest.Kind)
	}
	if manifest.Version == "" || manifest.ReleaseTag != "v"+manifest.Version {
		return ReleaseManifest{}, fmt.Errorf("inconsistent release tag %q and version %q", manifest.ReleaseTag, manifest.Version)
	}
	if expectTag != "" && manifest.ReleaseTag != expectTag {
		return ReleaseManifest{}, fmt.Errorf("release tag mismatch: got %q, want %q", manifest.ReleaseTag, expectTag)
	}
	if manifest.PostgreSQL.Version == "" || !strings.HasPrefix(manifest.PostgreSQL.ReleaseTag, "postgresql-"+manifest.PostgreSQL.Version+"-") {
		return ReleaseManifest{}, fmt.Errorf("invalid pinned postgresql metadata (%q / %q)", manifest.PostgreSQL.Version, manifest.PostgreSQL.ReleaseTag)
	}
	return manifest, nil
}

func (m ReleaseManifest) TargetArtifacts(target string) (ArtifactEntry, string, string, error) {
	bundle, ok := m.ServerBundles[target]
	if !ok {
		return ArtifactEntry{}, "", "", fmt.Errorf("release %s does not include server bundle for target %s", m.ReleaseTag, target)
	}
	if err := validateArtifactEntry("server_bundles", target, bundle); err != nil {
		return ArtifactEntry{}, "", "", err
	}
	pgTarget, ok := m.PostgreSQL.Targets[target]
	if !ok {
		return ArtifactEntry{}, "", "", fmt.Errorf("release %s does not pin PostgreSQL archive for target %s", m.ReleaseTag, target)
	}
	if strings.TrimSpace(pgTarget.Filename) == "" || strings.ContainsAny(pgTarget.Filename, `/\`) {
		return ArtifactEntry{}, "", "", fmt.Errorf("invalid pinned PostgreSQL filename %q", pgTarget.Filename)
	}
	if !isHexString(pgTarget.SHA256, 64) {
		return ArtifactEntry{}, "", "", fmt.Errorf("invalid pinned PostgreSQL sha256 for target %s", target)
	}
	return bundle, pgTarget.Filename, pgTarget.SHA256, nil
}
