package webcontract

import (
	"strings"
	"testing"
)

const mappedFixtureGo = `package api
import (
	"encoding/json"
	"net/http"
)
type Router struct{ mux *http.ServeMux }
type patchBody struct {
	Role string ~json:"role"~
	Note string ~json:"note"~
}

var _ = patchBody{}

func decodeKeys(r *http.Request, dst *map[string]json.RawMessage, keys ...string) {
	_ = json.NewDecoder(r.Body).Decode(dst)
}
func field(raw map[string]json.RawMessage, key, message string) { _ = raw[key] }
func (rt *Router) routes() { rt.mux.HandleFunc("PATCH /api/v3/things", rt.patch) }
func (rt *Router) patch(w http.ResponseWriter, r *http.Request) {
	var raw map[string]json.RawMessage
	decodeKeys(r, &raw, "role")
	field(raw, "role", "Role must be a string.")
`

const mappedFixtureSpec = `openapi: 3.1.0
paths:
  /api/v3/things:
    patch:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
      responses: {}
`

func TestRequestBodyDecodedIntoAMapMustReadTheDeclaredKeys(t *testing.T) {
	scope := apiScope()
	scope.mapped = map[string]string{"PATCH /api/v3/things": "patchBody"}
	cases := []struct{ name, rest, want string }{
		{"the declared keys", "_ = raw[\"note\"]\n}\n", ""},
		{"a key read and not declared", "_ = raw[\"note\"]\n_ = raw[\"extra\"]\n}\n", "declares [note role]"},
		{"a key declared and not read", "}\n", "declares [note role]"},
		{"a map walked whole", "_ = raw[\"note\"]\nfor range raw {\n}\n}\n", "cannot be listed"},
	}
	for _, c := range cases {
		_, err := rewriteRequests(t, mappedFixtureGo+c.rest, mappedFixtureSpec, scope)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}
