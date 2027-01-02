package main

import (
	"context"
	"fmt"
	"log/slog"

	"odea/server/internal/adapters/localstore"
	"odea/server/internal/adapters/s3"
	"odea/server/internal/ports"
)

func openObjectStore(ctx context.Context, cfg config, logger *slog.Logger, cleanups *cleanupStack) (ports.ObjectStore, error) {
	if err := validateStorageConflict(cfg.S3Endpoint, cfg.AttachmentsDir); err != nil {
		return nil, err
	}
	if cfg.AttachmentsDir != "" {
		store, err := localstore.New(cfg.AttachmentsDir)
		if err != nil {
			return nil, fmt.Errorf("init local attachment store: %w", err)
		}
		logger.Info("using local directory attachment store", slog.String("dir", cfg.AttachmentsDir))
		return store, nil
	}
	if cfg.S3Endpoint == "" {
		logger.Warn("ODEA_S3_ENDPOINT and ODEA_ATTACHMENTS_DIR not set; using in-memory attachment store")
		return s3.NewMemoryObjectStore(), nil
	}
	s3Store, err := openS3ObjectStore(cfg)
	if err != nil {
		return nil, err
	}
	if err := s3Store.EnsureBucket(ctx); err != nil {
		s3Store.CloseIdleConnections()
		return nil, fmt.Errorf("ensure s3 bucket: %w", err)
	}
	cleanups.add(s3Store.CloseIdleConnections)
	return s3Store, nil
}

func openReencryptObjectStore(cfg config) (ports.ObjectStore, func(), error) {
	if err := validateStorageConflict(cfg.S3Endpoint, cfg.AttachmentsDir); err != nil {
		return nil, func() {}, err
	}
	if cfg.AttachmentsDir != "" {
		store, err := localstore.New(cfg.AttachmentsDir)
		if err != nil {
			return nil, func() {}, fmt.Errorf("init local attachment store: %w", err)
		}
		return store, func() {}, nil
	}
	if cfg.S3Endpoint != "" {
		s3Store, err := openS3ObjectStore(cfg)
		if err != nil {
			return nil, func() {}, err
		}
		return s3Store, s3Store.CloseIdleConnections, nil
	}
	return nil, func() {}, nil
}

func openS3ObjectStore(cfg config) (*s3.ObjectStore, error) {
	s3Store, err := s3.NewObjectStore(s3.Config{
		Endpoint:  cfg.S3Endpoint,
		AccessKey: cfg.S3AccessKey,
		SecretKey: cfg.S3SecretKey,
		Bucket:    cfg.S3Bucket,
		Region:    cfg.S3Region,
		UseSSL:    cfg.S3UseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("init s3 object store: %w", err)
	}
	return s3Store, nil
}
