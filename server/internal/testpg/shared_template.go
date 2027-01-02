package testpg

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
)

func migrationsFingerprint(fsys fs.FS) (string, error) {
	names, err := sortedMigrationNames(fsys)
	if err != nil {
		return "", err
	}
	hasher := sha256.New()
	sep := []byte{0}
	for _, name := range names {
		data, readErr := fs.ReadFile(fsys, name)
		if readErr != nil {
			return "", fmt.Errorf("read migration %s: %w", name, readErr)
		}
		_, _ = hasher.Write([]byte(name))
		_, _ = hasher.Write(sep)
		_, _ = hasher.Write(data)
		_, _ = hasher.Write(sep)
	}
	sum := hasher.Sum(nil)
	return hex.EncodeToString(sum[:6]), nil
}

func sharedTemplateName(fingerprint string) string {
	return "template_agora_" + fingerprint
}

func advisoryLockKey(dbName string) int64 {
	sum := sha256.Sum256([]byte(dbName))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}

func (srv *sharedServer) ensureExternalTemplate(
	ctx context.Context,
	tmplName string,
	buildFn func(context.Context) error,
) error {
	adminConn, err := pgx.Connect(ctx, srv.dsnForDB(defaultAdminDB))
	if err != nil {
		return fmt.Errorf("connect admin db: %w", err)
	}
	lockKey := advisoryLockKey(tmplName)
	if _, lockErr := adminConn.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockKey); lockErr != nil {
		_ = adminConn.Close(ctx)
		return fmt.Errorf("acquire advisory lock for %s: %w", tmplName, lockErr)
	}
	defer func() {
		unlockCtx, unlockCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer unlockCancel()
		_, _ = adminConn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, lockKey)
		_ = adminConn.Close(unlockCtx)
	}()

	var isTemplate bool
	queryErr := adminConn.QueryRow(ctx,
		`SELECT datistemplate FROM pg_database WHERE datname = $1`,
		tmplName,
	).Scan(&isTemplate)
	if queryErr == nil && isTemplate {
		return nil
	}
	if queryErr != nil && !errors.Is(queryErr, pgx.ErrNoRows) {
		return fmt.Errorf("check template db %s: %w", tmplName, queryErr)
	}

	if _, dropErr := adminConn.Exec(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS %q WITH (FORCE)`, tmplName)); dropErr != nil {
		return fmt.Errorf("drop incomplete template db %s: %w", tmplName, dropErr)
	}

	if buildErr := buildFn(ctx); buildErr != nil {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		_, _ = adminConn.Exec(cleanupCtx, fmt.Sprintf(`DROP DATABASE IF EXISTS %q WITH (FORCE)`, tmplName))
		cleanupCancel()
		return buildErr
	}

	_, _ = adminConn.Exec(ctx,
		`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`,
		tmplName,
	)
	if _, markErr := adminConn.Exec(ctx, fmt.Sprintf(`ALTER DATABASE %q WITH IS_TEMPLATE true`, tmplName)); markErr != nil {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		_, _ = adminConn.Exec(cleanupCtx, fmt.Sprintf(`DROP DATABASE IF EXISTS %q WITH (FORCE)`, tmplName))
		cleanupCancel()
		return fmt.Errorf("mark %s as template: %w", tmplName, markErr)
	}
	return nil
}
