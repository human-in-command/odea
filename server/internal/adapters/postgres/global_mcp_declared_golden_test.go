package postgres

import (
	"testing"

	"odea/server/internal/testgolden"
)

func TestAuditableGlobalMCPNamesGolden(t *testing.T) {
	t.Parallel()
	const mcp = `"mcp": {"project_mode": "injected", "global_scope": "auditable", "detected_global_mcps": ["a", "b"]}`
	docs := []string{
		``, `{}`, `[1]`, `{` + mcp + `}`, `{"state": "absent", ` + mcp + `}`, `{"state": " absent ", ` + mcp + `}`,
		`{"state": 3, ` + mcp + `}`, `{"mcp": null}`, `{"mcp": 3}`, `{"MCP": {"global_scope": "auditable"}}`,
	}
	var got [][]string
	for _, doc := range docs {
		got = append(got, auditableGlobalMCPNames([]byte(doc)))
	}
	testgolden.Assert(t, "auditable_global_mcps", got)
}
