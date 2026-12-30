package postgres

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

type recordedSearchQuery struct {
	sql  string
	args []any
}

type fakeSearchTx struct {
	pgx.Tx
	queries []recordedSearchQuery
	nextRow func(sql string) [][]any
}

func (f *fakeSearchTx) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	f.queries = append(f.queries, recordedSearchQuery{
		sql:  sql,
		args: slices.Clone(args),
	})
	var rows [][]any
	if f.nextRow != nil {
		rows = f.nextRow(sql)
	}
	return &fakeSearchRows{rows: rows}, nil
}

type fakeSearchRows struct {
	pgx.Rows
	rows [][]any
	idx  int
}

func (r *fakeSearchRows) Close() {}

func (r *fakeSearchRows) Err() error { return nil }

func (r *fakeSearchRows) Next() bool {
	if r.idx >= len(r.rows) {
		return false
	}
	r.idx++
	return true
}

func (r *fakeSearchRows) Scan(dest ...any) error {
	row := r.rows[r.idx-1]
	if len(dest) != len(row) {
		return fmt.Errorf("scan dest len %d != row len %d", len(dest), len(row))
	}
	for i := range dest {
		switch d := dest[i].(type) {
		case *int64:
			*d = row[i].(int64)
		default:
			return fmt.Errorf("unsupported scan dest %T", dest[i])
		}
	}
	return nil
}

var sqlPlaceholderRe = regexp.MustCompile(`\$(\d+)`)

func maxSQLPlaceholder(sql string) int {
	maxIdx := 0
	for _, m := range sqlPlaceholderRe.FindAllStringSubmatch(sql, -1) {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > maxIdx {
			maxIdx = n
		}
	}
	return maxIdx
}

func assertCacheDescribeArgs(t *testing.T, label string, recorded recordedSearchQuery) []any {
	t.Helper()
	if len(recorded.args) == 0 {
		t.Fatalf("%s: expected pgx.QueryExecModeCacheDescribe as first arg, got no args", label)
	}
	mode, ok := recorded.args[0].(pgx.QueryExecMode)
	if !ok || mode != pgx.QueryExecModeCacheDescribe {
		t.Fatalf("%s: args[0] = %#v (%T), want pgx.QueryExecModeCacheDescribe", label, recorded.args[0], recorded.args[0])
	}
	sqlArgs := recorded.args[1:]
	if maxIdx := maxSQLPlaceholder(recorded.sql); maxIdx != len(sqlArgs) {
		t.Fatalf("%s: max SQL placeholder $%d != len(sqlArgs) %d", label, maxIdx, len(sqlArgs))
	}
	return sqlArgs
}

func TestMemorySearchQueriesUseCacheDescribe(t *testing.T) {
	t.Parallel()

	ring, err := domain.NewSecretKeyRing("v1", bytes.Repeat([]byte{0x11}, domain.SecretKeySizeBytes))
	if err != nil {
		t.Fatalf("NewSecretKeyRing: %v", err)
	}
	query, ref := domain.BuildMemorySearchQuery(domain.MemorySearchInput{
		Text:     "zebra",
		ThreadID: 42,
		Limit:    15,
	})
	if ref != nil {
		t.Fatalf("BuildMemorySearchQuery: %s", ref.Why)
	}
	scope := memoryports.SearchScope{
		ThreadIDs:         []int64{42, 99},
		AgentID:           5,
		SessionID:         11,
		ByProject:         true,
		ProjectSessionIDs: []int64{11, 12},
	}

	runWithFakeTx := func(repo *MemorySearchRepo, fn func(context.Context) error) []recordedSearchQuery {
		tx := &fakeSearchTx{
			nextRow: func(sql string) [][]any {
				if strings.Contains(sql, "SELECT DISTINCT COALESCE(t.owner_user_id, 0)") {
					return [][]any{{int64(7), int64(0)}}
				}
				return nil
			},
		}
		ctx := context.WithValue(context.Background(), txContextKey{}, txState{tx: tx})
		if err := fn(ctx); err != nil {
			t.Fatalf("search call failed: %v", err)
		}
		return tx.queries
	}

	plainRepo := NewMemorySearchRepo(nil, domain.SecretKeyRing{})
	encRepo := NewMemorySearchRepo(nil, ring)

	queries := runWithFakeTx(plainRepo, func(ctx context.Context) error {
		_, err := plainRepo.FindMatches(ctx, scope, query)
		return err
	})
	if len(queries) != 1 {
		t.Fatalf("FindMatches plain query count = %d, want 1", len(queries))
	}
	sqlArgs := assertCacheDescribeArgs(t, "FindMatches(plain)", queries[0])
	if gotIDs, ok := sqlArgs[0].([]int64); !ok || !slices.Equal(gotIDs, scope.ThreadIDs) {
		t.Fatalf("FindMatches(plain) $1 = %#v, want %v", sqlArgs[0], scope.ThreadIDs)
	}
	if gotLimit, ok := sqlArgs[len(sqlArgs)-1].(int); !ok || gotLimit != query.Limit {
		t.Fatalf("FindMatches(plain) limit = %#v, want %d", sqlArgs[len(sqlArgs)-1], query.Limit)
	}

	queries = runWithFakeTx(encRepo, func(ctx context.Context) error {
		_, err := encRepo.FindMatches(ctx, scope, query)
		return err
	})
	if len(queries) != 3 {
		t.Fatalf("FindMatches encrypted query count = %d, want 3", len(queries))
	}
	for i, name := range []string{"FindMatches(enc-plain)", "FindMatches(tenant-scopes)", "FindMatches(enc-candidates)"} {
		args := assertCacheDescribeArgs(t, name, queries[i])
		if gotIDs, ok := args[0].([]int64); !ok || !slices.Equal(gotIDs, scope.ThreadIDs) {
			t.Fatalf("%s $1 = %#v, want %v", name, args[0], scope.ThreadIDs)
		}
		if gotThreadID, ok := args[1].(int64); !ok || gotThreadID != query.ThreadID {
			t.Fatalf("%s $2 = %#v, want %d", name, args[1], query.ThreadID)
		}
	}

	queries = runWithFakeTx(plainRepo, func(ctx context.Context) error {
		_, err := plainRepo.CountJoinable(ctx, scope, query)
		return err
	})
	if len(queries) != 1 {
		t.Fatalf("CountJoinable plain query count = %d, want 1", len(queries))
	}
	sqlArgs = assertCacheDescribeArgs(t, "CountJoinable(plain)", queries[0])
	if gotIDs, ok := sqlArgs[0].([]int64); !ok || !slices.Equal(gotIDs, scope.ThreadIDs) {
		t.Fatalf("CountJoinable(plain) $1 = %#v, want %v", sqlArgs[0], scope.ThreadIDs)
	}

	queries = runWithFakeTx(encRepo, func(ctx context.Context) error {
		_, err := encRepo.CountJoinable(ctx, scope, query)
		return err
	})
	if len(queries) != 3 {
		t.Fatalf("CountJoinable encrypted query count = %d, want 3", len(queries))
	}
	for i, name := range []string{"CountJoinable(enc-plain)", "CountJoinable(tenant-scopes)", "CountJoinable(enc-candidates)"} {
		args := assertCacheDescribeArgs(t, name, queries[i])
		if gotIDs, ok := args[0].([]int64); !ok || !slices.Equal(gotIDs, scope.ThreadIDs) {
			t.Fatalf("%s $1 = %#v, want %v", name, args[0], scope.ThreadIDs)
		}
		if gotThreadID, ok := args[1].(int64); !ok || gotThreadID != query.ThreadID {
			t.Fatalf("%s $2 = %#v, want %d", name, args[1], query.ThreadID)
		}
	}

	tx := &fakeSearchTx{}
	if _, err := queryEncryptedCandidates(context.Background(), tx, "SELECT $1::bigint, $2::text", int64(7), "ok"); err != nil {
		t.Fatalf("queryEncryptedCandidates: %v", err)
	}
	if len(tx.queries) != 1 {
		t.Fatalf("queryEncryptedCandidates query count = %d, want 1", len(tx.queries))
	}
	directArgs := assertCacheDescribeArgs(t, "queryEncryptedCandidates", tx.queries[0])
	if directArgs[0] != int64(7) || directArgs[1] != "ok" {
		t.Fatalf("queryEncryptedCandidates args = %#v, want [7 \"ok\"]", directArgs)
	}
}
