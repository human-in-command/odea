package orchestration

import (
	"encoding/json"
	"testing"
)

func TestDeclaredModelList(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ models, want string }{
		{``, ``},
		{`null`, ``},
		{`[]`, `[]`},
		{`["a", {"id": "b"}]`, `["a",{"id":"b"}]`},
	} {
		declaration := map[string]json.RawMessage{"other": json.RawMessage(`1`)}
		if c.models != "" {
			declaration["models"] = json.RawMessage(c.models)
		}
		if got := string(declaredModelList(declaration)); got != c.want {
			t.Errorf("models %q: got %q, want %q", c.models, got, c.want)
		}
	}
}
