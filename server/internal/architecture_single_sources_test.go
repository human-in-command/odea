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

var retiredColumns = []struct {
	table, owner string
	columns      []string
}{
	{table: "sessions", owner: "session_deliverers", columns: []string{"deliverer", "deliverer_at"}},
	{table: "decks", owner: "deck_threads.pinned_at/pinned_by", columns: []string{"pinned_at", "pinned_by"}},
	{table: "attachments", owner: "message_files", columns: []string{"message_id"}},
}

var (
	levelOverrideReadPattern  = regexp.MustCompile(`(?i)\bSELECT\b[\s\S]*?\bFROM\s+user_level_overrides\b`)
	levelOverrideWritePattern = regexp.MustCompile(`(?i)\b(?:INSERT\s+INTO|UPDATE)\s+user_level_overrides\b`)
	levelOverrideZeroPattern  = regexp.MustCompile(`(?i)\brank\s*=\s*0\b`)
	sqlNotAnAlias             = map[string]bool{"where": true, "set": true, "join": true, "left": true, "on": true, "order": true, "group": true, "for": true, "inner": true, "limit": true, "returning": true}
)

func retiredColumnUses(sql string) []string {
	var found []string
	for _, r := range retiredColumns {
		refs := regexp.MustCompile(`(?i)\b(?:FROM|JOIN|UPDATE|INTO)\s+`+r.table+`\b(?:\s+(?:AS\s+)?([a-z_]\w*))?`).FindAllStringSubmatch(sql, -1)
		if len(refs) == 0 {
			continue
		}
		for _, column := range r.columns {
			qualifiers := []string{r.table}
			bare := false
			for _, ref := range refs {
				if alias := ref[1]; alias != "" && !sqlNotAnAlias[strings.ToLower(alias)] {
					qualifiers = append(qualifiers, alias)
				} else {
					bare = true
				}
			}
			used := regexp.MustCompile(`(?i)\b(?:`+strings.Join(qualifiers, "|")+`)\.`+column+`\b`).MatchString(sql) ||
				regexp.MustCompile(`(?i)\bINSERT\s+INTO\s+`+r.table+`\s*\([^)]*\b`+column+`\b`).MatchString(sql) ||
				bare && regexp.MustCompile(`(?i)(?:^|[^.\w'])`+column+`\b`).MatchString(regexp.MustCompile(`(?i)\bAS\s+`+column+`\b`).ReplaceAllString(sql, ""))
			if used {
				found = append(found, fmt.Sprintf("%s.%s is retired: use %s", r.table, column, r.owner))
			}
		}
	}
	if levelOverrideWritePattern.MatchString(sql) {
		found = append(found, "user_level_overrides is no longer written: use user_level_model_choices")
	}
	if levelOverrideReadPattern.MatchString(sql) && !levelOverrideZeroPattern.MatchString(sql) {
		found = append(found, "only the rank = 0 rows of user_level_overrides are read")
	}
	return found
}

func TestArchitectureNoRetiredColumnSQL(t *testing.T) {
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
			for _, found := range retiredColumnUses(text) {
				t.Error(formatArchFailure(
					fmt.Sprintf("%s:%d: %s", path, files.Position(node.Pos()).Line, found),
					"each fact has one authoritative table; the old column stays empty until a major version drops it",
					"read and write the owning table",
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

func TestRetiredColumnSQLDetector(t *testing.T) {
	t.Parallel()
	for sql, want := range map[string]bool{
		`SELECT s.id, s.deliverer FROM sessions s`:                                    true,
		`UPDATE sessions SET deliverer_at = $2 WHERE id = $1`:                         true,
		`SELECT sd.renewed_at AS deliverer_at FROM sessions s`:                        false,
		`SELECT sd.deliverer FROM sessions s JOIN session_deliverers sd ON TRUE`:      false,
		`SELECT dk.pinned_at FROM decks dk`:                                           true,
		`INSERT INTO decks (thread_id, pinned_at) VALUES ($1, $2)`:                    true,
		`SELECT dt.pinned_at FROM decks d JOIN deck_threads dt ON dt.deck_id = d.id`:  false,
		`SELECT id, message_id, name FROM attachments WHERE id = $1`:                  true,
		`SELECT att.message_id FROM attachments att`:                                  true,
		`SELECT mf.message_id FROM message_files mf JOIN attachments att ON TRUE`:     false,
		`SELECT rank FROM user_level_overrides WHERE owner_user_id = $1`:              true,
		`SELECT rank FROM user_level_overrides WHERE owner_user_id = $1 AND rank = 0`: false,
		`DELETE FROM user_level_overrides WHERE owner_user_id = $1`:                   false,
		`INSERT INTO user_level_overrides (owner_user_id, rank) VALUES ($1, $2)`:      true,
	} {
		if got := retiredColumnUses(sql); (len(got) > 0) != want {
			t.Errorf("%q: %v, want detected %v", sql, got, want)
		}
	}
}
