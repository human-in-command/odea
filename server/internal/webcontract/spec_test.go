package webcontract

import "testing"

func TestReadSpecCountsTransitionalAliasesAsDocumentedRoutes(t *testing.T) {
	spec, err := ReadSpec([]byte(`
paths:
  /api/v3/projects/{repo_id}:
    get: {responses: {}}
x-odea-transitional-aliases:
- {method: GET, alias: '/api/v3/repositories/{repo_id}', canonical: '/api/v3/projects/{repo_id}'}
- {method: GET, alias: '/api/v3/projects/{id}', canonical: '/api/v3/projects/{repo_id}'}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.ops) != 2 {
		t.Fatalf("ops = %d, want 2 (an alias never replaces a documented operation)", len(spec.ops))
	}
	if _, ok := spec.ops["GET /api/v3/repositories/{}"]; !ok {
		t.Error("the alias is not a documented route")
	}
}
