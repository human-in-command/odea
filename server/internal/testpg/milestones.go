package testpg

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

const milestoneStep = 15

func sortedMigrationNames(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations dir: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

func milestoneIndexFor(sortedNames []string, beforePrefix string, step int) (int, int) {
	targetIdx := sort.SearchStrings(sortedNames, beforePrefix)
	if step <= 0 {
		return 0, targetIdx
	}
	return (targetIdx / step) * step, targetIdx
}

func migrationSliceFS(base fs.FS, sortedNames []string, fromIdx, toIdx int) (fs.FS, error) {
	if fromIdx < 0 || toIdx < fromIdx || toIdx > len(sortedNames) {
		return nil, fmt.Errorf("invalid migration slice [%d:%d] for %d files", fromIdx, toIdx, len(sortedNames))
	}
	mem := fstest.MapFS{}
	for idx := fromIdx; idx < toIdx; idx++ {
		name := sortedNames[idx]
		data, err := fs.ReadFile(base, name)
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", name, err)
		}
		mem[name] = &fstest.MapFile{Data: data}
	}
	return mem, nil
}

func milestoneTemplateName(baseName string, milestoneIdx int) string {
	return fmt.Sprintf("%s_m%04d", baseName, milestoneIdx)
}

func sortedMilestoneKeysDesc(templates map[int]string) []int {
	keys := make([]int, 0, len(templates))
	for idx := range templates {
		keys = append(keys, idx)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(keys)))
	return keys
}

func NewDatabaseBeforeMigration(tst *testing.T, beforePrefix string) *pgxpool.Pool {
	tst.Helper()
	if testing.Short() {
		tst.Skip("skipping PostgreSQL integration test in -short mode")
	}
	if os.Getenv("ODEA_TEST_PG_SKIP") == "1" {
		tst.Skip("skipping PostgreSQL integration test: ODEA_TEST_PG_SKIP=1")
	}

	global.ensureStarted()
	if global.skipReason != "" {
		SkipOrFatal(tst, "%s", global.skipReason)
	}
	if global.initErr != nil {
		tst.Fatalf("testpg: shared PostgreSQL initialization failed: %v", global.initErr)
	}

	sortedNames, err := sortedMigrationNames(migrations.FS)
	if err != nil {
		tst.Fatalf("testpg: list embedded migrations: %v", err)
	}
	milestoneIdx, targetIdx := milestoneIndexFor(sortedNames, beforePrefix, milestoneStep)

	sourceTemplate := ""
	if milestoneIdx > 0 {
		sourceTemplate, err = global.ensureMilestone(milestoneIdx, sortedNames)
		if err != nil {
			tst.Fatalf("testpg: prepare milestone %d for %s: %v", milestoneIdx, beforePrefix, err)
		}
	}

	dbName := fmt.Sprintf("test_%d_%d", os.Getpid(), global.dbSeq.Add(1))
	if err := global.createDatabaseFromTemplate(dbName, sourceTemplate); err != nil {
		tst.Fatalf("testpg: create database %s from %q: %v", dbName, sourceTemplate, err)
	}

	dsn := global.dsnForDB(dbName)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		global.dropDatabase(dbName)
		tst.Fatalf("testpg: connect pool for %s: %v", dbName, err)
	}

	tst.Cleanup(func() {
		pool.Close()
		global.dropDatabase(dbName)
	})

	if targetIdx > milestoneIdx {
		remainderFS, err := migrationSliceFS(migrations.FS, sortedNames, milestoneIdx, targetIdx)
		if err != nil {
			tst.Fatalf("testpg: slice migrations [%d:%d] for %s: %v", milestoneIdx, targetIdx, beforePrefix, err)
		}
		if err := postgres.MigrateFromFS(ctx, pool, remainderFS); err != nil {
			tst.Fatalf("testpg: apply pre-%s migrations [%d:%d]: %v", beforePrefix, milestoneIdx, targetIdx, err)
		}
	}

	return pool
}

func (srv *sharedServer) ensureMilestone(milestoneIdx int, sortedNames []string) (string, error) {
	if milestoneIdx <= 0 {
		return "", nil
	}
	srv.milestoneMu.Lock()
	defer srv.milestoneMu.Unlock()

	if existing, ok := srv.milestoneTemplates[milestoneIdx]; ok {
		return existing, nil
	}
	if srv.milestoneTemplates == nil {
		srv.milestoneTemplates = make(map[int]string)
	}
	for idx := milestoneStep; idx <= milestoneIdx; idx += milestoneStep {
		if _, ok := srv.milestoneTemplates[idx]; ok {
			continue
		}
		prevIdx := idx - milestoneStep
		prevTemplate := ""
		if prevIdx > 0 {
			prevTemplate = srv.milestoneTemplates[prevIdx]
		}
		tmplName := milestoneTemplateName(srv.templateName, idx)
		if err := srv.buildMilestoneTemplate(tmplName, prevTemplate, sortedNames, prevIdx, idx); err != nil {
			return "", err
		}
		srv.milestoneTemplates[idx] = tmplName
	}
	return srv.milestoneTemplates[milestoneIdx], nil
}

func (srv *sharedServer) buildMilestoneTemplate(
	tmplName, sourceTemplate string,
	sortedNames []string,
	fromIdx, toIdx int,
) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if srv.external {
		srv.dropTemplateIfExists(ctx, tmplName)
	}
	if err := srv.createDatabaseFromTemplate(tmplName, sourceTemplate); err != nil {
		return fmt.Errorf("create milestone db %s: %w", tmplName, err)
	}

	sliceFS, err := migrationSliceFS(migrations.FS, sortedNames, fromIdx, toIdx)
	if err != nil {
		srv.dropDatabase(tmplName)
		return fmt.Errorf("slice migrations [%d:%d] for %s: %w", fromIdx, toIdx, tmplName, err)
	}

	tmplPool, err := postgres.NewPool(ctx, srv.dsnForDB(tmplName))
	if err != nil {
		srv.dropDatabase(tmplName)
		return fmt.Errorf("connect milestone db %s: %w", tmplName, err)
	}
	migErr := postgres.MigrateFromFS(ctx, tmplPool, sliceFS)
	tmplPool.Close()
	if migErr != nil {
		srv.dropDatabase(tmplName)
		return fmt.Errorf("migrate milestone db %s [%d:%d]: %w", tmplName, fromIdx, toIdx, migErr)
	}

	if err := srv.markTemplate(ctx, tmplName); err != nil {
		srv.dropDatabase(tmplName)
		return err
	}
	return nil
}

func (srv *sharedServer) dropTemplateIfExists(ctx context.Context, dbName string) {
	if dbName == "" {
		return
	}
	adminConn, err := pgx.Connect(ctx, srv.dsnForDB(defaultAdminDB))
	if err != nil {
		return
	}
	defer func() { _ = adminConn.Close(ctx) }()

	_, _ = adminConn.Exec(ctx, fmt.Sprintf(`ALTER DATABASE %q WITH IS_TEMPLATE false`, dbName))
	_, _ = adminConn.Exec(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS %q WITH (FORCE)`, dbName))
}

func (srv *sharedServer) markTemplate(ctx context.Context, dbName string) error {
	adminConn, err := pgx.Connect(ctx, srv.dsnForDB(defaultAdminDB))
	if err != nil {
		return fmt.Errorf("connect admin db: %w", err)
	}
	defer func() { _ = adminConn.Close(ctx) }()

	_, _ = adminConn.Exec(ctx,
		`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`,
		dbName,
	)
	if _, err := adminConn.Exec(ctx, fmt.Sprintf(`ALTER DATABASE %q WITH IS_TEMPLATE true`, dbName)); err != nil {
		return fmt.Errorf("mark %s as template: %w", dbName, err)
	}
	return nil
}
