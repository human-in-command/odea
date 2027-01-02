package localserver

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"odea/connector/internal/machine"
)

func (m Manager) fetchVerifiedManifests(
	ctx context.Context,
	fetcher ReleaseFetcher,
	baseURL, versionTag, target string,
	trustedKeys map[string]ed25519.PublicKey,
) (ReleaseManifest, ArtifactEntry, PostgresManifest, ArtifactEntry, error) {
	relURL, relSigURL := ReleaseManifestURLs(baseURL, versionTag)
	relBytes, err := fetcher.FetchBounded(ctx, relURL, MaxManifestBytes)
	if err != nil {
		return ReleaseManifest{}, ArtifactEntry{}, PostgresManifest{}, ArtifactEntry{}, err
	}
	relSigBytes, err := fetcher.FetchBounded(ctx, relSigURL, MaxSignatureBytes)
	if err != nil {
		return ReleaseManifest{}, ArtifactEntry{}, PostgresManifest{}, ArtifactEntry{}, err
	}
	relManifest, err := VerifyReleaseManifest(relBytes, string(relSigBytes), trustedKeys, versionTag)
	if err != nil {
		return ReleaseManifest{}, ArtifactEntry{}, PostgresManifest{}, ArtifactEntry{}, err
	}
	bundleEntry, pgFilename, pgSHA256, err := relManifest.TargetArtifacts(target)
	if err != nil {
		return ReleaseManifest{}, ArtifactEntry{}, PostgresManifest{}, ArtifactEntry{}, err
	}

	pgManifestURL := TagAssetURL(baseURL, relManifest.PostgreSQL.ReleaseTag, "postgresql-manifest.json")
	pgSigURL := TagAssetURL(baseURL, relManifest.PostgreSQL.ReleaseTag, "postgresql-manifest.json.sig")
	pgBytes, err := fetcher.FetchBounded(ctx, pgManifestURL, MaxManifestBytes)
	if err != nil {
		return ReleaseManifest{}, ArtifactEntry{}, PostgresManifest{}, ArtifactEntry{}, err
	}
	pgSigBytes, err := fetcher.FetchBounded(ctx, pgSigURL, MaxSignatureBytes)
	if err != nil {
		return ReleaseManifest{}, ArtifactEntry{}, PostgresManifest{}, ArtifactEntry{}, err
	}
	pgManifest, pgEntry, err := VerifyPostgresManifest(pgBytes, string(pgSigBytes), trustedKeys, relManifest.PostgreSQL.ReleaseTag, target, pgFilename, pgSHA256)
	if err != nil {
		return ReleaseManifest{}, ArtifactEntry{}, PostgresManifest{}, ArtifactEntry{}, err
	}
	return relManifest, bundleEntry, pgManifest, pgEntry, nil
}

func (m Manager) downloadAndExtractAll(
	ctx context.Context,
	fetcher ReleaseFetcher,
	baseURL string,
	relManifest ReleaseManifest,
	bundleEntry ArtifactEntry,
	pgManifest PostgresManifest,
	pgEntry ArtifactEntry,
	out io.Writer,
) error {
	stageDir, err := os.MkdirTemp(m.Layout.TmpDir, "install-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	bundleArchive := filepath.Join(stageDir, bundleEntry.Filename)
	bundleURL := TagAssetURL(baseURL, relManifest.ReleaseTag, bundleEntry.Filename)
	_, _ = fmt.Fprintf(out, "Downloading %s...\n", bundleEntry.Filename)
	if err := fetcher.DownloadVerifiedFile(ctx, bundleURL, bundleArchive, bundleEntry.Size, bundleEntry.SHA256); err != nil {
		return err
	}

	pgArchive := filepath.Join(stageDir, pgEntry.Filename)
	pgURL := TagAssetURL(baseURL, pgManifest.ReleaseTag, pgEntry.Filename)
	_, _ = fmt.Fprintf(out, "Downloading %s...\n", pgEntry.Filename)
	if err := fetcher.DownloadVerifiedFile(ctx, pgURL, pgArchive, pgEntry.Size, pgEntry.SHA256); err != nil {
		return err
	}

	extractor := ArchiveExtractor{}
	bundleStage := filepath.Join(stageDir, "bundle")
	if err := extractor.ExtractBundle(bundleArchive, bundleStage); err != nil {
		return fmt.Errorf("extract server bundle: %w", err)
	}
	pgStage := filepath.Join(stageDir, "pg")
	if err := extractor.ExtractPostgres(pgArchive, pgStage); err != nil {
		return fmt.Errorf("extract PostgreSQL archive: %w", err)
	}
	return m.placeExtractedFiles(bundleStage, pgStage)
}

func (m Manager) placeExtractedFiles(bundleStage, pgStage string) error {
	serverName := filepath.Base(m.Layout.ServerBinary)
	connName := filepath.Base(m.Layout.ConnectorBinary)
	stagedServer := filepath.Join(bundleStage, serverName)
	stagedConn := filepath.Join(bundleStage, connName)
	stagedWeb := filepath.Join(bundleStage, "web")

	if !machine.IsRegularFile(stagedServer) {
		return fmt.Errorf("server bundle is missing %s", serverName)
	}
	if !machine.IsDir(stagedWeb) {
		return errors.New("server bundle is missing web/ directory")
	}
	if !machine.IsRegularFile(filepath.Join(pgStage, "bin", filepath.Base(m.Layout.PostgresBinary("postgres")))) {
		return errors.New("PostgreSQL archive is missing bin/postgres")
	}

	if err := moveFileReplacing(stagedServer, m.Layout.ServerBinary, 0o700); err != nil {
		return err
	}
	if machine.IsRegularFile(stagedConn) {
		if err := moveFileReplacing(stagedConn, m.Layout.ConnectorBinary, 0o700); err != nil {
			return err
		}
	}
	if err := replaceDirAtomically(stagedWeb, m.Layout.WebDir); err != nil {
		return err
	}
	if err := replaceDirAtomically(pgStage, m.Layout.PGDir); err != nil {
		return err
	}
	return machine.ProtectDir(m.Layout.Root)
}

func (m Manager) prepareConfigAndSecrets(listenAddr string, relManifest ReleaseManifest, pgManifest PostgresManifest, target string, noService bool) (ServerConfig, ServerSecrets, error) {
	var sec ServerSecrets
	var err error
	if machine.IsRegularFile(m.Layout.SecretsPath) {
		sec, err = LoadServerSecrets(m.Layout.SecretsPath)
		if err != nil {
			return ServerConfig{}, ServerSecrets{}, fmt.Errorf("load preserved secrets: %w", err)
		}
	} else {
		sec, err = GenerateServerSecrets(m.Deps.RandReader)
		if err != nil {
			return ServerConfig{}, ServerSecrets{}, err
		}
		if err := SaveServerSecrets(m.Layout.SecretsPath, sec); err != nil {
			return ServerConfig{}, ServerSecrets{}, err
		}
	}

	pgPort := 0
	if m.Layout.GOOS == "windows" {
		preferred := DefaultPGPort
		if existing, loadErr := LoadServerConfig(m.Layout.ConfigPath); loadErr == nil && existing.PGPort > 0 {
			preferred = existing.PGPort
		}
		pgPort, err = m.portChecker().AllocateLoopbackPort(preferred)
		if err != nil {
			return ServerConfig{}, ServerSecrets{}, err
		}
	}

	cfg := ServerConfig{
		Format:         ConfigFormat,
		ListenAddr:     listenAddr,
		PGPort:         pgPort,
		PGDatabase:     DefaultDatabase,
		PGAdminRole:    DefaultAdminRole,
		PGAppRole:      DefaultAppRole,
		OdeaVersion:    relManifest.Version,
		PGVersion:      pgManifest.PostgreSQL.Version,
		PGReleaseTag:   pgManifest.ReleaseTag,
		Target:         target,
		ServiceEnabled: !noService,
	}
	if err := SaveServerConfig(m.Layout.ConfigPath, cfg); err != nil {
		return ServerConfig{}, ServerSecrets{}, err
	}
	return cfg, sec, nil
}

func resolveTrustedKeys(override map[string]ed25519.PublicKey) (map[string]ed25519.PublicKey, error) {
	if len(override) > 0 {
		return override, nil
	}
	return DefaultTrustedPublicKeys()
}

func moveFileReplacing(srcPath, dstPath string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o700); err != nil {
		return err
	}
	_ = os.Remove(dstPath)
	if err := os.Rename(srcPath, dstPath); err != nil {
		if copyErr := machine.Copy(srcPath, dstPath); copyErr != nil {
			return copyErr
		}
		_ = os.Remove(srcPath)
	}
	return os.Chmod(dstPath, mode)
}

func replaceDirAtomically(srcDir, dstDir string) error {
	backupDir := dstDir + ".old"
	_ = os.RemoveAll(backupDir)
	hadOld := false
	if machine.Exists(dstDir) {
		if err := os.Rename(dstDir, backupDir); err != nil {
			return err
		}
		hadOld = true
	}
	if err := os.Rename(srcDir, dstDir); err != nil {
		if hadOld {
			_ = os.Rename(backupDir, dstDir)
		}
		return err
	}
	if hadOld {
		_ = os.RemoveAll(backupDir)
	}
	return nil
}
