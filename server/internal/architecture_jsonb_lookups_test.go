package internal_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Hot filters and joins use typed columns: these per-file counts of SQL JSONB
// operators only go down, and an entry leaves at zero (#2915).
var postgresJSONBLookupCeilings = map[string]int{
	"auto_answers_repo.go":               1,
	"content_repo_deck_files_message.go": 1,
	"content_repo_decks.go":              5,
	"content_repo_support.go":            6,
	"content_repo_versions_read.go":      5,
	"handoff_repo_lifecycle.go":          3,
	"incident_repo.go":                   1,
	"levels_panel_repo.go":               2,
	"machine_return_sql.go":              1,
	"messaging_repo_threads.go":          1,
	"messaging_repo_wakeups.go":          4,
	"orchestration_repo_actions.go":      14,
	"orchestration_repo_handoffs.go":     4,
	"orchestration_repo_launches.go":     7,
	"permission_wait_repo.go":            2,
	"projects_repo.go":                   2,
	"session_pulse_repo.go":              8,
	"session_repo_lifecycle.go":          2,
	"session_usage_models_repo.go":       1,
	"session_usage_window_repo.go":       2,
	"thread_detail_list_repo.go":         2,
	"thread_zdr.go":                      8,
	"ui_actions_repo.go":                 3,
	"ui_for_you_history_entries_sql.go":  2,
	"ui_for_you_sql.go":                  1,
	"ui_overview_sessions_sql.go":        2,
	"ui_thread_context_repo.go":          2,
	"warm_hibernate_repo.go":             6,
	"worker_repo.go":                     11,
	"worker_repo_credit.go":              11,
	"worker_repo_credit_sql.go":          1,
	"worker_repo_handoffs.go":            10,
	"worker_repo_sessions.go":            8,
	"worker_repo_thread_launches.go":     1,
}

// The <-> tsquery operator and prose arrows such as "a -> b" are not JSONB.
func countSQLJSONBOperators(text string) int {
	count := 0
	for i := 0; i < len(text); {
		if strings.HasPrefix(text[i:], "->>") {
			count++
			i += 3
			continue
		}
		if strings.HasPrefix(text[i:], "?|") {
			count++
			i += 2
			continue
		}
		if strings.HasPrefix(text[i:], "->") && (i == 0 || text[i-1] != '<') && isSQLJSONBRHS(text[i+2:]) {
			count++
			i += 2
			continue
		}
		i++
	}
	return count
}

func isSQLJSONBRHS(rest string) bool {
	trimmed := strings.TrimLeft(rest, " \t\r\n")
	if len(trimmed) == 0 {
		return false
	}
	c := trimmed[0]
	return c == '\'' || c == '"' || c == '$' || (c >= '0' && c <= '9')
}

func countFileSQLJSONBOperators(file *ast.File) int {
	total := 0
	ast.Inspect(file, func(node ast.Node) bool {
		lit, ok := node.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		text, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		total += countSQLJSONBOperators(text)
		return true
	})
	return total
}

func checkPostgresJSONBLookups(dir string, ceilings map[string]int) (int, []string, error) {
	counts := make(map[string]int)
	scanned := 0
	err := filepath.WalkDir(dir, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		_, _, file, err := readAndParse(filePath)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, filePath)
		if err != nil {
			return err
		}
		scanned++
		counts[filepath.ToSlash(rel)] = countFileSQLJSONBOperators(file)
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	if scanned == 0 {
		return 0, nil, fmt.Errorf("scanned 0 Go files in %s", dir)
	}

	const (
		rule     = "hot SQL lookups must use typed columns; JSONB -> / ->> / ?| operators in adapters/postgres/ are capped by a descending ceiling"
		whatToDo = "extract a typed column or lower the ceiling in server/internal/architecture_jsonb_lookups_test.go"
		guide    = "AGENT_GUIDES/database.md"
	)

	var names []string
	for name := range counts {
		names = append(names, name)
	}
	sort.Strings(names)

	total := 0
	var failures []string
	for _, name := range names {
		current := counts[name]
		total += current
		allowed, known := ceilings[name]
		failures = append(failures, checkRatchetCount(
			"server/internal/adapters/postgres/"+name,
			current, allowed, known,
			"postgres adapter file", "SQL JSONB operator(s)",
			rule, whatToDo, guide,
		)...)
	}

	var ceilingNames []string
	for name := range ceilings {
		ceilingNames = append(ceilingNames, name)
	}
	sort.Strings(ceilingNames)
	for _, name := range ceilingNames {
		if ceilings[name] <= 0 {
			failures = append(failures, formatArchFailure(
				fmt.Sprintf("server/internal/adapters/postgres/%s:1: JSONB ceiling %d must be removed when zero", name, ceilings[name]),
				rule, whatToDo, guide,
			))
		} else if _, exists := counts[name]; !exists {
			failures = append(failures, formatArchFailure(
				fmt.Sprintf("server/internal/adapters/postgres/%s:1: stale JSONB ceiling %d for removed file", name, ceilings[name]),
				rule, whatToDo, guide,
			))
		}
	}
	return total, failures, nil
}

func TestArchitecturePostgresJSONBLookupCeiling(t *testing.T) {
	t.Parallel()
	_, failures, err := checkPostgresJSONBLookups(filepath.Join("adapters", "postgres"), postgresJSONBLookupCeilings)
	if err != nil {
		t.Fatal(err)
	}
	for _, failure := range failures {
		t.Error(failure)
	}
}

func TestCountSQLJSONBOperators(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		text string
		want int
	}{
		{"text extraction", `SELECT a.parameters->>'role' FROM actions a`, 1},
		{"nested object then text", `WHERE event_data->'credit'->>'provider' = $1`, 2},
		{"array index extraction", `WHERE (m.confidences ->> 0)::int >= $2`, 1},
		{"any key exists", `WHERE a.parameters ?| ARRAY['a', 'b']`, 1},
		{"chained numeric", `SELECT x->0->1`, 2},
		{"param rhs", `SELECT i.capabilities->'missing'->>$2`, 2},
		{"tsquery phrase ignored", ` <-> `, 0},
		{"error arrow ignored", `inherit shade %d -> %d: %w`, 0},
		{"plain sql", `SELECT result_session_id FROM actions WHERE credit_switch`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := countSQLJSONBOperators(tc.text); got != tc.want {
				t.Errorf("countSQLJSONBOperators(%q) = %d, want %d", tc.text, got, tc.want)
			}
		})
	}
}

func TestPostgresJSONBLookupRatchet(t *testing.T) {
	t.Parallel()
	const oneOp = "package postgres\nconst q = `SELECT parameters->>'role' FROM actions`\n"
	const twoOps = "package postgres\nconst q = `SELECT parameters->'a'->>'b' FROM actions`\n"
	const zeroOps = "package postgres\nconst q = `SELECT result_session_id FROM actions`\n"

	dir := t.TempDir()
	writeSource(t, dir, "repo.go", oneOp)

	if total, failures, err := checkPostgresJSONBLookups(dir, map[string]int{"repo.go": 1}); err != nil || total != 1 || len(failures) != 0 {
		t.Fatalf("at ceiling: total=%d failures=%v err=%v", total, failures, err)
	}
	if _, failures, err := checkPostgresJSONBLookups(dir, map[string]int{}); err != nil || len(failures) != 1 {
		t.Fatalf("uncapped new file: failures=%v err=%v", failures, err)
	}
	if _, failures, err := checkPostgresJSONBLookups(dir, map[string]int{"repo.go": 2}); err != nil || len(failures) != 1 || !strings.Contains(failures[0], "lower the ceiling") {
		t.Fatalf("ceiling above real count: failures=%v err=%v", failures, err)
	}
	writeSource(t, dir, "repo.go", twoOps)
	if _, failures, err := checkPostgresJSONBLookups(dir, map[string]int{"repo.go": 1}); err != nil || len(failures) != 1 || !strings.Contains(failures[0], "exceeds baseline 1") {
		t.Fatalf("growth above ceiling: failures=%v err=%v", failures, err)
	}
	writeSource(t, dir, "repo.go", zeroOps)
	if total, failures, err := checkPostgresJSONBLookups(dir, map[string]int{}); err != nil || total != 0 || len(failures) != 0 {
		t.Fatalf("clean file: total=%d failures=%v err=%v", total, failures, err)
	}
}
