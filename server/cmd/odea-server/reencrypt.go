package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/adapters/s3"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// reencryptCommand is the maintenance argument that replaces the content key.
const reencryptCommand = "reencrypt"

// Exit codes of the reencrypt command.
const (
	reencryptDone       = 0 // every row opens with the active key
	reencryptIncomplete = 1 // rows left unreadable, or a failure
	reencryptBadConfig  = 2
)

// reencryptKeys loads the key ring of the command. It refuses a key that lasts
// only as long as the process: what it sealed would be lost when it exits.
func reencryptKeys(cfg config, logger *slog.Logger) (domain.SecretKeyRing, error) {
	if domain.ContentKeyStateOf(cfg.SecretKeyHex) != domain.ContentKeyLasting {
		return domain.SecretKeyRing{}, errors.New("ODEA_SECRET_KEY is not set: contents can only be moved to a lasting key")
	}
	if cfg.DatabaseURL == "" {
		return domain.SecretKeyRing{}, errors.New("ODEA_DATABASE_URL is not set")
	}
	return loadSecretKeys(cfg, logger)
}

// runReencrypt moves every encrypted content to the active key and returns the
// exit code. It logs counts, never a content or a key.
func runReencrypt(ctx context.Context, args []string, getenv func(string) string, logger *slog.Logger) int {
	cfg, err := parseConfig(args, getenv)
	if err != nil {
		logger.Error("invalid server configuration", slog.String("error", err.Error()))
		return reencryptBadConfig
	}
	ring, err := reencryptKeys(cfg, logger)
	if err != nil {
		logger.Error("invalid server configuration", slog.String("error", err.Error()))
		return reencryptBadConfig
	}
	report, err := reencryptDatabase(ctx, cfg, ring)
	return finishReencrypt(logger, report, err)
}

func reencryptDatabase(ctx context.Context, cfg config, ring domain.SecretKeyRing) (contentapp.ReencryptReport, error) {
	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return contentapp.ReencryptReport{}, fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	keyState := domain.ContentKeyStateOf(cfg.SecretKeyHex)
	effectiveMode, err := postgres.ResolveContentEncryptionInstallSetting(ctx, pool, cfg.ContentEncryptionExplicit, cfg.ContentEncryption, keyState)
	if err != nil {
		return contentapp.ReencryptReport{}, fmt.Errorf("resolve content encryption setting: %w", err)
	}
	target := domain.ResolveContentReencryptTarget(effectiveMode, cfg.ContentEncryptionExplicit)

	var objects ports.ObjectStore
	if cfg.S3Endpoint != "" {
		s3Store, err := s3.NewObjectStore(s3.Config{
			Endpoint:  cfg.S3Endpoint,
			AccessKey: cfg.S3AccessKey,
			SecretKey: cfg.S3SecretKey,
			Bucket:    cfg.S3Bucket,
			Region:    cfg.S3Region,
			UseSSL:    cfg.S3UseSSL,
		})
		if err != nil {
			return contentapp.ReencryptReport{}, fmt.Errorf("init s3 object store: %w", err)
		}
		defer s3Store.CloseIdleConnections()
		objects = s3Store
	}

	repo := postgres.NewContentRepo(pool).WithContentEncryption(effectiveMode, ring)
	pass := contentapp.NewReencryptor(postgres.NewTxManager(pool), repo, ring).
		WithCredentialStore(repo).
		WithContentStore(repo).
		WithObjectStore(objects).
		WithTarget(target).
		WithKeyState(keyState)
	return pass.Run(ctx)
}

func finishReencrypt(logger *slog.Logger, report contentapp.ReencryptReport, err error) int {
	counts := []any{
		slog.Int("resealed", report.Resealed),
		slog.Int("decrypted", report.Decrypted),
		slog.Int("already_current", report.Current),
		slog.Int("unreadable", report.Unreadable),
		slog.Int("erased_meanwhile", report.Gone),
	}
	switch {
	case err != nil:
		logger.Error("re-encryption interrupted; keep the former keys and run it again",
			append(counts, slog.String("error", err.Error()))...)
		return reencryptIncomplete
	case report.Unreadable > 0:
		logger.Error("re-encryption incomplete: some contents open with no configured key and were left as they are; keep the former keys", counts...)
		return reencryptIncomplete
	}
	logger.Info("re-encryption done: every encrypted content opens with the active key", counts...)
	return reencryptDone
}
