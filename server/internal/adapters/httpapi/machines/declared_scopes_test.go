package machines

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

func TestDeclaredScopes(t *testing.T) {
	if got := declaredScopes(nil); got != nil {
		t.Fatalf("no declaration: %+v", got)
	}
	if got := declaredScopes(map[string]json.RawMessage{"roots": json.RawMessage(`[]`)}); got != nil {
		t.Fatalf("older connector: %+v", got)
	}
	got := declaredScopes(map[string]json.RawMessage{"scopes": json.RawMessage(
		`{"state":"ok","items":[{"name":"odea-a-1","kind":"shared","processes":1,"main_process":"node"}]}`)})
	if got == nil || got.State != apiv3.ScopesStateOK || len(got.Items) != 1 || got.Items[0].Kind != apiv3.ScopeKindShared {
		t.Fatalf("declared: %+v", got)
	}
}
