package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
)

func ResolveContentEncryptionInstallSetting(
	ctx context.Context,
	pool *pgxpool.Pool,
	explicitEnv bool,
	envMode domain.ContentEncryptionMode,
	keyState domain.ContentKeyState,
) (domain.ContentEncryptionMode, error) {
	if explicitEnv {
		mode, _, err := domain.ResolveContentEncryptionMode(true, envMode, nil, false, keyState)
		return mode, err
	}
	if pool == nil {
		mode, _, err := domain.ResolveContentEncryptionMode(false, envMode, nil, false, keyState)
		return mode, err
	}
	stored, found, err := loadStoredContentEncryptionDefault(ctx, pool)
	if err != nil {
		return "", err
	}
	if found {
		mode, _, err := domain.ResolveContentEncryptionMode(false, envMode, &stored, false, keyState)
		return mode, err
	}
	hasData, err := hasExistingInstallData(ctx, pool)
	if err != nil {
		return "", err
	}
	mode, persist, err := domain.ResolveContentEncryptionMode(false, envMode, nil, hasData, keyState)
	if err != nil || persist == nil {
		return mode, err
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO platform_settings (key, value)
		VALUES ($1, $2)
		ON CONFLICT (key) DO NOTHING
	`, domain.PlatformSettingContentEncryptionDefault, string(*persist)); err != nil {
		return "", fmt.Errorf("persist %s: %w", domain.PlatformSettingContentEncryptionDefault, err)
	}
	stored, found, err = loadStoredContentEncryptionDefault(ctx, pool)
	if err != nil {
		return "", err
	}
	if !found {
		return mode, nil
	}
	resolved, _, err := domain.ResolveContentEncryptionMode(false, envMode, &stored, hasData, keyState)
	return resolved, err
}

func loadStoredContentEncryptionDefault(ctx context.Context, pool *pgxpool.Pool) (domain.ContentEncryptionMode, bool, error) {
	var raw string
	err := pool.QueryRow(ctx, `
		SELECT value FROM platform_settings WHERE key = $1
	`, domain.PlatformSettingContentEncryptionDefault).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("load %s: %w", domain.PlatformSettingContentEncryptionDefault, err)
	}
	parsed, err := domain.ParseStoredContentEncryptionDefault(raw)
	if err != nil {
		return "", false, err
	}
	return parsed, true, nil
}

func hasExistingInstallData(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM users)
		    OR EXISTS (SELECT 1 FROM threads)
		    OR EXISTS (SELECT 1 FROM machines)
		    OR EXISTS (SELECT 1 FROM messages)
		    OR EXISTS (SELECT 1 FROM documents)
		    OR EXISTS (SELECT 1 FROM decks)
		    OR EXISTS (SELECT 1 FROM presets)
		    OR EXISTS (SELECT 1 FROM attachments)
	`).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check existing installation data: %w", err)
	}
	return exists, nil
}
