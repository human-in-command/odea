package internal_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	silentEventJSONBFilterPattern = regexp.MustCompile(
		`(?i)\bevent_data\s*\?\||` +
			`\bevent\s*(?:<>|!=|=)\s*'waiting_turn'|` +
			`\bevent_data\s*\?\s*'(?:session|access|acces|archive_doc|pin_doc|epingle_doc|archive_action|pin_action|version|block|bloc|block_id|document|document_id|successor|handoff|handoff_id|successor_session_id|releve|provider|provider_label|provider_libelle|credit|credit_moved)'`,
	)
	insertMessagesColsPattern = regexp.MustCompile(`(?is)\bINSERT\s+INTO\s+messages\s*\(([^)]+)\)\s*(VALUES\s*\(([^;]+)|SELECT\b([^;]+))`)
	updateMessagesSetPattern  = regexp.MustCompile(`(?is)\bUPDATE\s+messages\b.*?\bSET\s+(.*?)(?:\bWHERE\b|\bRETURNING\b|\bFROM\b|$)`)
	sqlIdentifierRe           = regexp.MustCompile(`\b[a-z_][a-z0-9_]*\b`)
	updateEventColAssignRe    = regexp.MustCompile(`(?i)\b(?:event|event_data)\s*=`)
	updateSilentColAssignRe   = regexp.MustCompile(`(?i)\bsilent\s*=`)
)

func silentEventSQLFilterMatches(source string) []string {
	return silentEventJSONBFilterPattern.FindAllString(source, -1)
}

func missingSilentWriteReason(source string) string {
	if m := insertMessagesColsPattern.FindStringSubmatch(source); m != nil {
		cols := sqlIdentifiers(m[1])
		body := strings.ToLower(m[2])
		canWriteSystem := strings.Contains(body, "'system'") || (!strings.Contains(body, "'message'") && !strings.Contains(body, "'request'"))
		if canWriteSystem && !cols["silent"] {
			return "INSERT INTO messages that can write a system row must set silent from domain.IsSilentSystemMessage"
		}
	}
	if m := updateMessagesSetPattern.FindStringSubmatch(source); m != nil {
		setClause := m[1]
		if updateEventColAssignRe.MatchString(setClause) && !updateSilentColAssignRe.MatchString(setClause) {
			return "UPDATE messages changing event or event_data must recompute silent from domain.IsSilentSystemMessage"
		}
	}
	return ""
}

func sqlIdentifiers(list string) map[string]bool {
	out := make(map[string]bool)
	for _, id := range sqlIdentifierRe.FindAllString(strings.ToLower(list), -1) {
		out[id] = true
	}
	return out
}

func TestArchitectureNoSilentEventSQLDuplication(t *testing.T) {
	root := filepath.Join("adapters", "postgres")
	scanned := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		_, files, file, err := readAndParse(path)
		if err != nil {
			return err
		}
		scanned++
		ast.Inspect(file, func(node ast.Node) bool {
			lit, ok := node.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			text, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			line := files.Position(node.Pos()).Line
			if found := silentEventSQLFilterMatches(text); len(found) > 0 {
				t.Error(formatArchFailure(
					fmt.Sprintf("%s:%d: duplicated silent-event SQL filter %q", path, line, found),
					"whether a system message is silent is decided once by domain.IsSilentSystemEvent and persisted in messages.silent",
					"filter on messages.silent instead of inspecting event_data in SQL",
					"AGENT_GUIDES/axioms.md",
				))
			}
			if reason := missingSilentWriteReason(text); reason != "" {
				t.Error(formatArchFailure(
					fmt.Sprintf("%s:%d: %s", path, line, reason),
					"messages.silent is computed on every write from domain.IsSilentSystemMessage so reads stay a single boolean check",
					"include the silent column bound to domain.IsSilentSystemMessage",
					"AGENT_GUIDES/axioms.md",
				))
			}
			return true
		})
		return nil
	})
	if err != nil || scanned == 0 {
		t.Fatalf("scanned %d files of %s: %v", scanned, root, err)
	}
}

func TestSilentMessageSQLDetector(t *testing.T) {
	t.Parallel()
	for source, want := range map[string]bool{
		`AND m.event_data ?| ARRAY['session', 'access']`:        true,
		`AND m.event <> 'waiting_turn'`:                         true,
		`AND m.event_data ? 'session'`:                          true,
		`AND m.event_data ? 'successor'`:                        true,
		`AND NOT m.silent`:                                      false,
		`AND (event_data ? 'fichiers' OR event_data ? 'files')`: false,
		`SELECT m.event_data FROM messages m`:                   false,
	} {
		if got := len(silentEventSQLFilterMatches(source)) > 0; got != want {
			t.Errorf("%q: detected %v, want %v", source, got, want)
		}
	}
}

func TestSilentMessageWriteDetector(t *testing.T) {
	t.Parallel()
	for source, wantMissing := range map[string]bool{
		`INSERT INTO messages (thread_id, kind, content, event, event_data) VALUES ($1, 'system', $2, $3, $4)`:             true,
		`INSERT INTO messages (thread_id, kind, content, event, event_data) VALUES ($1, $2, $3, $4, $5)`:                   true,
		`INSERT INTO messages (thread_id, kind, content, event, event_data, silent) VALUES ($1, 'system', $2, $3, $4, $5)`: false,
		`INSERT INTO messages (thread_id, kind, content, event, event_data) VALUES ($1, 'message', $2, $3, $4)`:            false,
		`INSERT INTO messages (thread_id, kind, content) VALUES ($1, 'request', $2)`:                                       false,
		`UPDATE messages SET content = $1, event_data = $2 WHERE id = $3`:                                                  true,
		`UPDATE messages SET content = $1, event_data = $2, silent = $4 WHERE id = $3`:                                     false,
		`UPDATE messages SET archived_at = $1 WHERE id = $2`:                                                               false,
	} {
		if got := missingSilentWriteReason(source) != ""; got != wantMissing {
			t.Errorf("%q: missing=%v, want %v", source, got, wantMissing)
		}
	}
}
