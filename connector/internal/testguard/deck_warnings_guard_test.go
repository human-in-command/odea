package testguard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoPanelRulesInOperations(t *testing.T) {
	opsDir, err := filepath.Abs(filepath.Join("..", "operations"))
	if err != nil {
		t.Fatal(err)
	}
	forbiddenOpsIdents := map[string]string{
		"opensDecision":       "panel eligibility rule belongs on the server",
		"panelDecided":        "panel verdict rule belongs on the server",
		"panelTitled":         "panel title rule belongs on the server",
		"panelHeading":        "panel title regex belongs on the server",
		"unrecommendedPanels": "unrecommended panel discovery belongs on the server",
		"seenNowLines":        "human visibility rule belongs on the server",
	}
	forbiddenWarningsIdents := map[string]string{
		"DeckResponse":  "deck_warnings_lines.go must not inspect DeckResponse",
		"BlockResponse": "deck_warnings_lines.go must not inspect BlockResponse",
		"deckBlocks":    "deck_warnings_lines.go must not walk deck blocks",
		"blockNumber":   "deck_warnings_lines.go must use DeckWarningPanel.Position",
		"getTyped":      "deck_warnings_lines.go must not perform a second read",
	}

	var faults []string
	err = filepath.WalkDir(opsDir, func(filePath string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(filePath, ".go") || strings.HasSuffix(filePath, "_test.go") {
			return err
		}
		fset := token.NewFileSet()
		parsedFile, err := parser.ParseFile(fset, filePath, nil, 0)
		if err != nil {
			return err
		}
		rel := filepath.Base(filePath)
		isWarningsFile := rel == "deck_warnings_lines.go"
		ast.Inspect(parsedFile, func(node ast.Node) bool {
			ident, ok := node.(*ast.Ident)
			if !ok {
				return true
			}
			if reason, bad := forbiddenOpsIdents[ident.Name]; bad {
				faults = append(faults, rel+": "+ident.Name+" ("+reason+")")
			}
			if isWarningsFile {
				if reason, bad := forbiddenWarningsIdents[ident.Name]; bad {
					faults = append(faults, rel+": "+ident.Name+" ("+reason+")")
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(faults) > 0 {
		t.Errorf("Found %d panel-rule violation(s) in connector/internal/operations:\n  %s",
			len(faults), strings.Join(faults, "\n  "))
	}
}
