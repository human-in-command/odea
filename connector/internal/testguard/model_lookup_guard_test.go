package testguard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var forbiddenConnectorCatalogAPI = map[string]string{
	"CatalogModel":         "indexes or inspects catalog models outside shared/modellookup",
	"CatalogModelFamily":   "indexes or inspects catalog families outside shared/modellookup",
	"CatalogContextWindow": "inspects catalog context windows outside shared/modellookup",
	"CatalogProvider":      "inspects catalog providers outside shared/modellookup",
	"CatalogTool":          "inspects catalog tools outside shared/modellookup",
	"AllEffortLevels":      "strips effort suffixes outside shared/modellookup",
}

var forbiddenConnectorCatalogFields = map[string]string{
	"WindowSuffixes":    "reads catalog window suffixes outside shared/modellookup",
	"QuotaScopes":       "reads catalog quota scopes outside shared/modellookup",
	"ExcludeSubstrings": "matches catalog family exclusions outside shared/modellookup",
	"RetiredInTools":    "checks catalog retired models outside shared/modellookup",
	"CanonicalPrefixes": "strips catalog vendor prefixes outside shared/modellookup",
	"DefaultScope":      "reads provider default scope outside shared/modellookup",
}

var forbiddenCatalogLocalFuncs = map[string]bool{
	"lookupShapes":        true,
	"stripDateSuffix":     true,
	"stripEffortSuffix":   true,
	"stripWindowSuffix":   true,
	"stripVersionSuffix":  true,
	"stripColonSuffix":    true,
	"matchFamily":         true,
	"indexModels":         true,
	"indexFamilies":       true,
	"indexWindowSuffixes": true,
	"indexProviders":      true,
	"indexTools":          true,
}

func checkConnectorModelLookupFile(relPath string, src []byte) ([]string, bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, relPath, src, 0)
	if err != nil {
		return nil, false, fmt.Errorf("parse %s: %w", relPath, err)
	}
	imports := make(map[string]string, len(file.Imports))
	usesSharedLookup := false
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if path == "odea/shared/modellookup" {
			usesSharedLookup = true
		}
		local := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			local = imp.Name.Name
		}
		imports[local] = path
	}

	slashRel := filepath.ToSlash(relPath)
	isCatalogPkg := strings.HasPrefix(slashRel, "internal/catalog/")
	allowsCatalogDTO := slashRel == "internal/catalog/catalog.go" || slashRel == "internal/catalog/store.go"

	var violations []string
	report := func(pos token.Pos, reason string) {
		loc := fset.Position(pos)
		violations = append(violations, fmt.Sprintf("%s:%d: %s", slashRel, loc.Line, reason))
	}

	ast.Inspect(file, func(node ast.Node) bool {
		switch item := node.(type) {
		case *ast.SelectorExpr:
			if reason, banned := forbiddenConnectorCatalogFields[item.Sel.Name]; banned {
				report(item.Pos(), fmt.Sprintf("selector .%s %s", item.Sel.Name, reason))
			}
			ident, ok := item.X.(*ast.Ident)
			if !ok || ident.Obj != nil {
				return true
			}
			if imports[ident.Name] != "odea/shared/apiv3" {
				return true
			}
			if reason, banned := forbiddenConnectorCatalogAPI[item.Sel.Name]; banned {
				report(item.Pos(), fmt.Sprintf("apiv3.%s %s", item.Sel.Name, reason))
			}
			if item.Sel.Name == "ModelCatalogResponse" && !allowsCatalogDTO {
				report(item.Pos(), "apiv3.ModelCatalogResponse referenced outside internal/catalog/{catalog,store}.go")
			}
		case *ast.FuncDecl:
			if isCatalogPkg && forbiddenCatalogLocalFuncs[item.Name.Name] {
				report(item.Pos(), fmt.Sprintf("func %s duplicates model lookup logic in connector/internal/catalog", item.Name.Name))
			}
		}
		return true
	})

	return violations, usesSharedLookup, nil
}

func TestNoSecondModelLookupInConnector(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("cannot find connector module root: %v", err)
	}
	var violations []string
	catalogUsesShared := false
	scanned := 0
	err = filepath.WalkDir(root, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")) && filePath != root {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(filePath, ".go") || strings.HasSuffix(filePath, "_test.go") {
			return nil
		}
		scanned++
		rel, err := filepath.Rel(root, filePath)
		if err != nil {
			return err
		}
		src, err := os.ReadFile(filePath)
		if err != nil {
			return err
		}
		found, usesShared, err := checkConnectorModelLookupFile(rel, src)
		if err != nil {
			return err
		}
		violations = append(violations, found...)
		if filepath.ToSlash(rel) == "internal/catalog/catalog.go" && usesShared {
			catalogUsesShared = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 30 {
		t.Fatalf("scanned only %d Go files under %s", scanned, root)
	}
	if !catalogUsesShared {
		t.Error("internal/catalog/catalog.go must import and delegate to odea/shared/modellookup")
	}
	if len(violations) > 0 {
		t.Errorf("second model catalog lookup found in connector/:\n  %s\nUse odea/shared/modellookup through internal/catalog instead.",
			strings.Join(violations, "\n  "))
	}
}

func TestModelLookupGuardRefusesSecondLookup(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		relPath string
		src     string
		wantBad int
	}{
		{
			name:    "delegating to shared modellookup passes",
			relPath: "internal/catalog/catalog.go",
			src:     "package catalog\nimport (\n\"odea/shared/apiv3\"\n\"odea/shared/modellookup\"\n)\nfunc f(r apiv3.ModelCatalogResponse) *modellookup.Index { return modellookup.NewIndex(r) }\n",
			wantBad: 0,
		},
		{
			name:    "reading WindowSuffixes refused",
			relPath: "internal/catalog/catalog.go",
			src:     "package catalog\nimport \"odea/shared/apiv3\"\nfunc f(r apiv3.ModelCatalogResponse) int { return len(r.WindowSuffixes) }\n",
			wantBad: 1,
		},
		{
			name:    "reading QuotaScopes refused",
			relPath: "internal/tools/gemini/models.go",
			src:     "package gemini\ntype m struct{ QuotaScopes map[string]string }\nfunc f(x m) int { return len(x.QuotaScopes) }\n",
			wantBad: 1,
		},
		{
			name:    "calling apiv3.AllEffortLevels refused",
			relPath: "internal/catalog/catalog.go",
			src:     "package catalog\nimport \"odea/shared/apiv3\"\nfunc f() int { return len(apiv3.AllEffortLevels()) }\n",
			wantBad: 1,
		},
		{
			name:    "referencing apiv3.ModelCatalogResponse outside internal/catalog refused",
			relPath: "internal/tools/claude/models.go",
			src:     "package claude\nimport \"odea/shared/apiv3\"\nfunc f(r apiv3.ModelCatalogResponse) string { return r.Version }\n",
			wantBad: 1,
		},
		{
			name:    "referencing apiv3.CatalogModel refused",
			relPath: "internal/catalog/catalog.go",
			src:     "package catalog\nimport \"odea/shared/apiv3\"\nvar x apiv3.CatalogModel\n",
			wantBad: 1,
		},
		{
			name:    "local stripDateSuffix in internal/catalog refused",
			relPath: "internal/catalog/catalog.go",
			src:     "package catalog\nfunc stripDateSuffix(name string) string { return name }\n",
			wantBad: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, _, err := checkConnectorModelLookupFile(tc.relPath, []byte(tc.src))
			if err != nil {
				t.Fatalf("check failed: %v", err)
			}
			if len(got) != tc.wantBad {
				t.Fatalf("got %d violations %v, want %d", len(got), got, tc.wantBad)
			}
		})
	}
}
