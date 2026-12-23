package webcontract

import (
	"slices"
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

func field(raw map[string]json.RawMessage, key, message string) { _ = raw[key] }
func changed(raw map[string]json.RawMessage, key string) { key = key + "x"; _ = raw[key] }
func ranged(raw map[string]json.RawMessage, key string) {
	for _, key = range []string{"x"} {
		_ = raw[key]
	}
}
func anything(v any) {}
func generic[T any](v T) {}

type applier interface{ apply(map[string]json.RawMessage) }

var injected applier
func (rt *Router) routes() { rt.mux.HandleFunc("PATCH /api/v3/things", rt.patch) }
func (rt *Router) patch(w http.ResponseWriter, r *http.Request) {
	var raw map[string]json.RawMessage
	_ = json.NewDecoder(r.Body).Decode(&raw)
	field(raw, "role", "Role must be a string.")
	_ = len(raw)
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
		{"a constant key of another shape", "_ = raw[\"note\"]\n_ = raw[\"extraKey\"]\n}\n", "declares [note role]"},
		{"a map given to another package", "_ = json.Unmarshal(nil, raw)\n}\n", "cannot be listed"},
		{"a helper parameter ranged over", "ranged(raw, \"note\")\n}\n", "cannot be listed"},
		{"a map encoded by address", "_ = raw[\"note\"]\n_, _ = json.Marshal(&raw)\n}\n", "cannot be listed"},
		{"a map walked whole", "for range raw {\n}\n}\n", "cannot be listed"},
		{"a map given to an interface", "injected.apply(raw)\n}\n", "cannot be listed"},
		{"a map given to a function variable", "var f func(map[string]json.RawMessage)\nf(raw)\n}\n", "cannot be listed"},
		{"a map given to a generic instance", "generic[map[string]json.RawMessage](raw)\n}\n", "cannot be listed"},
		{"a map given as any", "anything(raw)\n}\n", "cannot be listed"},
		{"a map kept elsewhere", "other := raw\n_ = other\n}\n", "cannot be listed"},
		{"a key from a loop", "for _, k := range []string{\"note\"} {\n_ = raw[k]\n}\n}\n", "cannot be listed"},
		{"a computed key", "k := \"no\"\nk += \"te\"\n_ = raw[k]\n}\n", "cannot be listed"},
		{"a key the helper changes", "changed(raw, \"note\")\n}\n", "cannot be listed"},
		{"a helper given a variable key", "k := \"note\"\nfield(raw, k, \"\")\n}\n", "cannot be listed"},
	}
	for _, c := range cases {
		_, err := rewriteRequests(t, mappedFixtureGo+c.rest, mappedFixtureSpec, scope)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestRequestBodyRestatedFromAMapIsWrittenWithoutReadingKeys(t *testing.T) {
	scope := apiScope()
	scope.restated = map[string]string{"PATCH /api/v3/things": "patchBody"}
	out, err := rewriteRequests(t, mappedFixtureGo+"for range raw {\n}\n}\n", mappedFixtureSpec, scope)
	if err != nil || !strings.Contains(string(out), "note:") {
		t.Fatalf("err = %v, document:\n%s", err, out)
	}
}

func TestRequestBodyWrittenInPlaceHoldsItsNestedStructsInPlace(t *testing.T) {
	scope := apiScope()
	scope.restated = map[string]string{"PATCH /api/v3/things": "listBody"}
	nested := "}\ntype entry struct {\nName string `json:\"name\"`\n}\n" +
		"type listBody struct {\n_ struct{} `api:\"inline\"`\nEntries []entry `json:\"entries\"`\n}\nvar _ = listBody{}\n"
	out, err := rewriteRequests(t, mappedFixtureGo+nested, mappedFixtureSpec, scope)
	if err != nil || !strings.Contains(string(out), "name:") || strings.Contains(string(out), "$ref") {
		t.Fatalf("err = %v, document:\n%s", err, out)
	}
}

func TestRequestGapOfANestedFieldIsNamedByItsPath(t *testing.T) {
	nested := "}\ntype entry struct {\nName string `json:\"name\" api:\"hidden\"`\n}\n" +
		"type listBody struct {\n_ struct{} `api:\"inline\"`\nOne entry `json:\"one\"`\nList []entry `json:\"list\"`\n" +
		"Keyed map[string]entry `json:\"keyed\"`\n}\nvar _ = listBody{}\n"
	pkg := fixture(t, requestSource(mappedFixtureGo+nested))
	builder := newRequestBuilder(pkg)
	builder.pattern = "PATCH /api/v3/things"
	builder.body(builder.pattern, "/api/v3/things", builder.lookupType("listBody").Type())
	want := []string{
		"PATCH /api/v3/things | one.name | hidden",
		"PATCH /api/v3/things | list[].name | hidden",
		"PATCH /api/v3/things | keyed{}.name | hidden",
	}
	if !slices.Equal(builder.gaps, want) {
		t.Errorf("gaps = %q, want %q", builder.gaps, want)
	}
}
