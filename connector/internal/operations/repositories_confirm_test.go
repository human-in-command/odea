package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

// `odea projects presence --confirm` resends the declaration with `confirmed: true`;
// without the flag the body carries no confirmation.
func TestProjectsPresenceSendsTheConfirmation(t *testing.T) {
	for _, tt := range []struct {
		name    string
		confirm bool
	}{{"without the flag", false}, {"with the flag", true}} {
		t.Run(tt.name, func(t *testing.T) {
			var sent map[string]any
			ops := testOps(t, func(method, path string, body any) (any, error) {
				switch {
				case method == "GET" && strings.HasPrefix(path, "/api/v3/projects/by-name"):
					return pyjson.O("id", int64(7), "display_name", "alpha"), nil
				case method == "PUT" && path == "/api/v3/projects/7/presences/box":
					obj, ok := body.(*pyjson.Object)
					if !ok {
						t.Fatalf("body is %T", body)
					}
					sent = map[string]any{}
					for _, k := range obj.Keys() {
						sent[k] = obj.Get(k)
					}
					return pyjson.O("id", int64(7), "display_name", "alpha"), nil
				}
				t.Fatalf("unexpected call: %s %s", method, path)
				return nil, nil
			})
			args := A{
				"operation": grammar.Str("presence"), "target": grammar.Str("alpha"),
				"path": grammar.Str("/srv/app"), "machine": grammar.Str("box"),
			}
			if tt.confirm {
				args["confirm"] = grammar.Bool(true)
			}
			if _, err := ops.projects(args, nil); err != nil {
				t.Fatalf("projects presence: %v", err)
			}
			if sent["path"] != "/srv/app" {
				t.Fatalf("body = %+v", sent)
			}
			got, has := sent["confirmed"]
			if tt.confirm && got != true {
				t.Fatalf("confirmed = %v, want true: %+v", got, sent)
			}
			if !tt.confirm && has {
				t.Fatalf("confirmed sent without the flag: %+v", sent)
			}
		})
	}
}
