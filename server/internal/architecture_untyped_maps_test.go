package internal_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strings"
	"testing"
)

// untypedMapAllowlist lists the only production server files allowed to use
// map[string]any or map[string]interface{}, with a reason per line explaining
// why the JSON shape is genuinely open/unstructured by nature.
var untypedMapAllowlist = map[string]string{
	"server/internal/domain/agent_public_name.go":      "recursive walk of arbitrary event_data JSON to extract agent handles and IDs across unknown event shapes",
	"server/internal/domain/errors.go":                 "openDetails alias for Refusal.Details, an open wire JSON object whose keys vary per refusal code",
	"server/internal/domain/session_names.go":          "LineFields alias for recursive walk of arbitrary system-line event JSON including unknown future events",
	"server/internal/domain/task_contract_delivery.go": "dynamic JSON Schema validator over arbitrary caller-provided JSON objects",
}

func isServerMapLayer(relative string) bool {
	return strings.HasPrefix(relative, "server/internal/app/") ||
		strings.HasPrefix(relative, "server/internal/domain/") ||
		strings.HasPrefix(relative, "server/internal/ports/") ||
		strings.HasPrefix(relative, "server/internal/adapters/") ||
		strings.HasPrefix(relative, "server/cmd/odea-server/")
}

func untypedMapLines(fileSet *token.FileSet, file *ast.File) []int {
	var lines []int
	ast.Inspect(file, func(node ast.Node) bool {
		if mapType, ok := node.(*ast.MapType); ok {
			if key, ok := mapType.Key.(*ast.Ident); ok && key.Name == "string" && isUntypedMapValue(mapType.Value) {
				lines = append(lines, fileSet.Position(mapType.Pos()).Line)
			}
		}
		return true
	})
	return lines
}

func checkServerUntypedMapFile(relative string, fileSet *token.FileSet, file *ast.File, allowlist map[string]string) []string {
	if !isServerMapLayer(relative) {
		return nil
	}
	lines := untypedMapLines(fileSet, file)
	if len(lines) == 0 {
		return nil
	}
	if reason, ok := allowlist[relative]; ok && strings.TrimSpace(reason) != "" {
		return nil
	}
	failures := make([]string, 0, len(lines))
	for _, line := range lines {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("%s:%d: untyped map[string]any or map[string]interface{} is forbidden", relative, line),
			"server code must use typed Go structs instead of map[string]any",
			"define a typed Go struct or json.RawMessage for genuinely free-form JSON",
			"AGENT_GUIDES/server.md and AGENT_GUIDES/objects.md",
		))
	}
	return failures
}

func checkServerUntypedMaps(root string, allowlist map[string]string) []string {
	files, err := productionFiles(root)
	if err != nil {
		return []string{err.Error()}
	}
	var failures []string
	seenAllowlisted := make(map[string]int, len(allowlist))
	for _, relative := range sortedFileNames(files) {
		if !isServerMapLayer(relative) {
			continue
		}
		_, fileSet, file, err := readAndParse(files[relative])
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		lines := untypedMapLines(fileSet, file)
		if _, ok := allowlist[relative]; ok {
			seenAllowlisted[relative] = len(lines)
		}
		failures = append(failures, checkServerUntypedMapFile(relative, fileSet, file, allowlist)...)
	}
	allowKeys := make([]string, 0, len(allowlist))
	for relative := range allowlist {
		allowKeys = append(allowKeys, relative)
	}
	sort.Strings(allowKeys)
	for _, relative := range allowKeys {
		reason := allowlist[relative]
		if strings.TrimSpace(reason) == "" {
			failures = append(failures, formatArchFailure(
				fmt.Sprintf("%s:1: untyped map allowlist entry is missing a reason", relative),
				"every untyped map allowlist entry must state why its JSON shape is open by nature",
				"add a concise reason or remove the file from untypedMapAllowlist",
				"AGENT_GUIDES/server.md and AGENT_GUIDES/objects.md",
			))
			continue
		}
		count, present := seenAllowlisted[relative]
		if !present || count == 0 {
			failures = append(failures, formatArchFailure(
				fmt.Sprintf("%s:1: stale untyped map allowlist entry (0 occurrences)", relative),
				"untyped map allowlist must not retain files without untyped maps",
				"remove the unused entry from untypedMapAllowlist",
				"AGENT_GUIDES/server.md and AGENT_GUIDES/objects.md",
			))
		}
	}
	sort.Strings(failures)
	return failures
}

func TestServerUntypedMapsProhibition(t *testing.T) {
	t.Parallel()
	const withAny = "package domain\n\nvar m = map[string]any{}\n"
	const withEmptyIface = "package app\n\nvar m = map[string]interface{}{}\n"
	const typed = "package domain\n\nvar m = map[string]int{}\n"

	t.Run("new map[string]any fails with file, line and guide", func(t *testing.T) {
		t.Parallel()
		for _, relative := range []string{
			"server/internal/domain/new.go",
			"server/internal/app/ui/new.go",
			"server/internal/ports/new.go",
			"server/internal/adapters/httpapi/new.go",
			"server/internal/adapters/postgres/new.go",
			"server/cmd/odea-server/new.go",
		} {
			root := t.TempDir()
			writeSource(t, root, relative, withAny)
			failures := checkServerUntypedMaps(root, map[string]string{})
			expectFailure(t, failures, relative+":3:")
			expectFailure(t, failures, "AGENT_GUIDES/server.md")
			expectFailure(t, failures, "AGENT_GUIDES/objects.md")
		}
	})

	t.Run("new map[string]interface{} fails with file and line", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		const file = "server/internal/app/ui/new.go"
		writeSource(t, root, file, withEmptyIface)
		failures := checkServerUntypedMaps(root, map[string]string{})
		expectFailure(t, failures, file+":3:")
	})

	t.Run("allowlisted file with reason passes", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		const file = "server/internal/domain/open.go"
		writeSource(t, root, file, withAny)
		expectPass(t, checkServerUntypedMaps(root, map[string]string{
			file: "genuinely open JSON shape by nature",
		}))
	})

	t.Run("stale allowlist entry fails when file is typed or missing", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		const file = "server/internal/domain/clean.go"
		writeSource(t, root, file, typed)
		expectFailure(t, checkServerUntypedMaps(root, map[string]string{
			file: "no longer needed",
		}), "stale untyped map allowlist entry")

		rootEmpty := t.TempDir()
		expectFailure(t, checkServerUntypedMaps(rootEmpty, map[string]string{
			"server/internal/domain/missing.go": "missing file",
		}), "stale untyped map allowlist entry")
	})

	t.Run("allowlist entry without reason fails", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		const file = "server/internal/domain/open.go"
		writeSource(t, root, file, withAny)
		expectFailure(t, checkServerUntypedMaps(root, map[string]string{
			file: "   ",
		}), "missing a reason")
	})
}
