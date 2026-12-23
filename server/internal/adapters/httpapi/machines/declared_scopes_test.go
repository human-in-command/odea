package machines

import (
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestDeclaredScopes(t *testing.T) {
	if got := declaredScopes(nil); got != nil {
		t.Fatalf("no declaration: %+v", got)
	}
	if got := declaredScopes(domain.ReadCapabilitiesObject([]byte(`{"roots":[]}`))); got != nil {
		t.Fatalf("older connector: %+v", got)
	}
	got := declaredScopes(domain.ReadCapabilitiesObject([]byte(
		`{"scopes":{"state":"ok","items":[{"name":"odea-a-1","kind":"shared","processes":1,"main_process":"node"}]}}`)))
	if got == nil || got.State != apiv3.ScopesStateOK || len(got.Items) != 1 || got.Items[0].Kind != apiv3.ScopeKindShared {
		t.Fatalf("declared: %+v", got)
	}
}
