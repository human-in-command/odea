package webcontract

import "testing"

func TestReadSpecIgnoresRemovedTransitionalAliasList(t *testing.T) {
	spec, err := ReadSpec([]byte(`
paths:
  /api/v3/projects/{repo_id}:
    get: {responses: {}}
x-odea-transitional-aliases:
- {method: GET, alias: '/api/v3/repositories/{repo_id}', canonical: '/api/v3/projects/{repo_id}'}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.ops) != 1 {
		t.Fatalf("ops = %d, want 1 (only paths are documented routes)", len(spec.ops))
	}
	if _, ok := spec.ops["GET /api/v3/repositories/{}"]; ok {
		t.Error("an address listed outside paths is still read as a documented route")
	}
}
