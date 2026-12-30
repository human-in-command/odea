package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestEveryJournalActionHasAWriter(t *testing.T) {
	awaited := map[domain.AuditAction]string{
		domain.AuditActionAdministratorWithdraw: "no code withdraws the administrator right yet",
		domain.AuditActionMembershipRoleChange:  "no code changes the role of a member yet",
		domain.AuditActionAccessLinkCreate:      "access links arrive with #1823",
		domain.AuditActionAccessLinkUse:         "access links arrive with #1823",
		domain.AuditActionAccessLinkExpire:      "access links arrive with #1823",
		domain.AuditActionAccessLinkRevoke:      "access links arrive with #1823",
	}
	names := auditActionNames(t)
	written := selectorsUsedBy(t, "adapters", "app")
	for _, kind := range domain.AllAdministrationKinds() {
		for _, action := range kind.AuditActions() {
			name, declared := names[action]
			if !declared {
				t.Errorf("%s has no AuditAction constant", action)
				continue
			}
			reason, waiting := awaited[action]
			switch {
			case !waiting && !written[name]:
				t.Errorf("%s (%s) has no writer", name, kind)
			case waiting && written[name]:
				t.Errorf("%s now has a writer: take it off the awaited list (%s)", name, reason)
			}
		}
	}
}

func auditActionNames(t *testing.T) map[domain.AuditAction]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join("domain", "audit_action.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	names := map[domain.AuditAction]string{}
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if !ok || len(spec.Values) != 1 {
			return true
		}
		if kind, ok := spec.Type.(*ast.Ident); !ok || kind.Name != "AuditAction" {
			return true
		}
		if literal, ok := spec.Values[0].(*ast.BasicLit); ok {
			value, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatal(err)
			}
			names[domain.AuditAction(value)] = spec.Names[0].Name
		}
		return true
	})
	return names
}

func selectorsUsedBy(t *testing.T, roots ...string) map[string]bool {
	t.Helper()
	used := map[string]bool{}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(node ast.Node) bool {
				if selector, ok := node.(*ast.SelectorExpr); ok {
					used[selector.Sel.Name] = true
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return used
}
