package webcontract

import (
	"bytes"
	"strings"
	"testing"
)

const requestFixtureGo = `package api
import (
	"encoding/json"
	"io"
	"net/http"
)
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	limited := http.MaxBytesReader(w, r.Body, 10)
	dec := json.NewDecoder(limited)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var trailing any
	return dec.Decode(&trailing)
}

type mode string

const (
	modeFast mode = "fast"
	modeSlow mode = "slow"
)

type part struct {
	Name string ~json:"name" api:"required,max=5,min=1"~
}

type createBody struct {
	Code    string            ~json:"code" api:"required,max=40" apiui:"required,max=40"~
	AsOwner bool              ~json:"as_owner" api:"default=false"~
	Login   *string           ~json:"login" api:"max=63"~
	Mode    mode              ~json:"mode"~
	Parts   []part            ~json:"parts" api:"max=20"~
	Labels  map[string]string ~json:"labels"~
	Count   int               ~json:"count" api:"min=1,default=2"~
	Raw     json.RawMessage   ~json:"raw" api:"type=string|integer"~
	Legacy  string            ~json:"legacy" api:"hidden"~
	_       *string           ~api:"unread,name=without_me"~
}

type batchBody struct {
	_  struct{} ~api:"inline,nullable,optional"~
	ID []int64  ~json:"ids" api:"required,max=3,itemmin=1"~
}

func (rt *Router) routes() {
	rt.mux.HandleFunc("POST /api/v3/things", rt.create)
	rt.mux.HandleFunc("POST /api/v3/batch", rt.batch)
}
func (rt *Router) create(w http.ResponseWriter, r *http.Request) {
	var body createBody
	_ = decodeJSON(w, r, &body)
	WriteJSON(w, 200, struct{}{})
}
func (rt *Router) batch(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 10))
	var body batchBody
	_ = json.Unmarshal(raw, &body)
	WriteJSON(w, 200, struct{}{})
}
`

const requestFixtureSpec = `openapi: 3.1.0
paths:
  /api/v3/things:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/CreateBody'
          text/plain:
            schema:
              type: string
      responses: {}
  /api/v3/batch:
    post:
      requestBody:
        required: false
        content:
          application/json:
            schema:
              anyOf:
                - properties:
                    ids:
                      items:
                        type: integer
                        minimum: 1
                      type: array
                      maxItems: 3
                  type: object
                  required:
                    - ids
                - type: 'null'
              title: Body
      responses: {}
components:
  schemas:
    CreateBody:
      properties:
        code:
          type: string
          maxLength: 40
          title: Code
        as_owner:
          type: boolean
          title: As Owner
          default: false
        login:
          anyOf:
            - type: string
              maxLength: 63
            - type: 'null'
          title: Login
        mode:
          type: string
          enum:
            - slow
            - fast
          title: Mode
        parts:
          items:
            $ref: '#/components/schemas/Part'
          type: array
          maxItems: 20
          title: Parts
        labels:
          additionalProperties:
            type: string
          type: object
          title: Labels
        count:
          type: integer
          minimum: 1
          title: Count
          default: 2
        raw:
          anyOf:
            - type: string
            - type: integer
          title: Raw
        without_me:
          anyOf:
            - type: string
            - type: 'null'
          title: Without Me
      additionalProperties: false
      type: object
      required:
        - code
      title: CreateBody
    Part:
      properties:
        name:
          type: string
          maxLength: 5
          minLength: 1
          title: Name
      additionalProperties: false
      type: object
      required:
        - name
      title: Part
`

// requestSource swaps the fixtures' ~ for the backquotes a raw string cannot hold.
func requestSource(src string) string { return strings.ReplaceAll(src, "~", "`") }

func rewriteRequests(t *testing.T, src, spec string, scope requestScope) ([]byte, error) {
	t.Helper()
	return rewriteOpenAPI(fixture(t, requestSource(src)), "/api/v3", []byte(spec), scope)
}

func apiScope(undocumented ...string) requestScope {
	scope := requestScope{areas: map[string]bool{"api": true}, undocumented: map[string]bool{}}
	for _, pattern := range undocumented {
		scope.undocumented[pattern] = true
	}
	return scope
}

// canonical is the document as the rewrite prints it with no area switched on.
func canonical(t *testing.T, src, spec string) []byte {
	t.Helper()
	out, err := rewriteRequests(t, src, spec, requestScope{})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRequestBodiesMatchingTheTypesLeaveTheDocumentAlone(t *testing.T) {
	spec := canonical(t, requestFixtureGo, requestFixtureSpec)
	out, err := rewriteRequests(t, requestFixtureGo, string(spec), apiScope())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, spec) {
		t.Fatalf("document changed:\n%s", out)
	}
}

func TestRequestBodiesCheckSeesAFieldRemovedOnEitherSide(t *testing.T) {
	spec := string(canonical(t, requestFixtureGo, requestFixtureSpec))
	inDocument := strings.Replace(spec, "        as_owner:\n          type: boolean\n          title: As Owner\n          default: false\n", "", 1)
	inCode := strings.Replace(requestFixtureGo, "	AsOwner bool              ~json:\"as_owner\" api:\"default=false\"~\n", "", 1)
	if inDocument == spec || inCode == requestFixtureGo {
		t.Fatal("the fixtures no longer hold the field")
	}
	for name, sides := range map[string][2]string{"document": {requestFixtureGo, inDocument}, "code": {inCode, spec}} {
		out, err := rewriteRequests(t, sides[0], sides[1], apiScope())
		if err != nil {
			t.Fatal(err)
		}
		if string(out) == sides[1] {
			t.Errorf("field removed from the %s: the check still passes", name)
		}
	}
}

func TestRequestGapsNameEveryFieldTheTwoSidesDiffOn(t *testing.T) {
	pkg := fixture(t, requestSource(requestFixtureGo))
	routes, err := Routes(pkg, "/api/v3")
	if err != nil {
		t.Fatal(err)
	}
	builder := newRequestBuilder(pkg)
	builder.body("POST /api/v3/things", "/api/v3/things", routes[1].body.types[0])
	want := "POST /api/v3/things | legacy | hidden;POST /api/v3/things | without_me | unread"
	if got := strings.Join(builder.gaps, ";"); got != want {
		t.Fatalf("gaps = %q, want %q", got, want)
	}
}

func TestRequestBodiesTakeTheUITagOnUIRoutes(t *testing.T) {
	src := `package api
type body struct {
	Note string ~json:"note" api:"max=10" apiui:"max=20"~
}
`
	pkg := fixture(t, requestSource(src))
	for path, want := range map[string]string{"/api/v3/x": "maxLength: 10", "/api/v3/ui/x": "maxLength: 20"} {
		builder := newRequestBuilder(pkg)
		builder.body("POST "+path, path, pkg.Types.Scope().Lookup("body").Type())
		if got := marshalNodeKey(builder.schemas["Body"]); !strings.Contains(got, want) {
			t.Errorf("%s: schema %q lacks %q", path, got, want)
		}
	}
}

func TestRequestBodiesTheGeneratorCannotWriteNameTheRoute(t *testing.T) {
	const head = `package api
import (
	"encoding/json"
	"io"
	"net/http"
)
type Router struct{ mux *http.ServeMux }
type own struct{}
type reader interface{ read(*http.Request) }
var later func(*http.Request)
var injected reader
type wrap struct{ r io.Reader }
type holder struct{ body io.Reader }
type deps struct{ check, other func(*http.Request) }
var wired = deps{check: header}
var unbound deps
var mixed = deps{check: header}
func header(r *http.Request) { _ = r.PathValue("x") }
func (*own) UnmarshalJSON([]byte) error { return nil }
func (rt *Router) routes() { rt.mux.HandleFunc("POST /api/v3/things", rt.create) }
var _ = json.RawMessage(nil)
var opaque func(any)
func (rt *Router) create(w http.ResponseWriter, r *http.Request) {
`
	const documented = `openapi: 3.1.0
paths:
  /api/v3/things:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
      responses: {}
`
	const bare = "openapi: 3.1.0\npaths:\n  /api/v3/things:\n    post:\n      responses: {}\n"
	decode := func(typ string) string {
		return "var body " + typ + "\n_ = json.NewDecoder(r.Body).Decode(&body)\n}\n"
	}
	cases := []struct {
		name, body, spec, want string
		listed                 []string
	}{
		{"passed on", "opaque(r.Body)\n}\n", documented, "cannot follow", nil},
		{"held in a literal", "_ = &wrap{r: http.MaxBytesReader(w, r.Body, 1)}\n}\n", documented, "cannot follow", nil},
		{"held in a field", "var x holder\nx.body = r.Body\n}\n", documented, "cannot follow", nil},
		{"held in a variable", "var rd io.Reader = r.Body\nopaque(rd)\n}\n", documented, "cannot follow", nil},
		{"read as a form", "_, _ = r.FormFile(\"file\")\n}\n", bare, "raw body", nil},
		{"read as text", "raw, _ := io.ReadAll(r.Body)\n_ = string(raw)\n}\n", documented, "a text", nil},
		{"request to a func variable", "later(r)\n}\n", documented, "cannot follow", nil},
		{"request to an unbound field", "unbound.other(r)\n}\n", documented, "cannot follow", nil},
		{"request to a field also holding a literal", "mixed.other = header\nmixed.other = func(*http.Request) {}\nmixed.other(r)\n}\n", documented, "cannot follow", nil},
		{"request to a field also holding a variable", "unbound.other = header\nunbound.other = later\nunbound.other(r)\n}\n", documented, "cannot follow", nil},
		{"request declared as any", "var x any = r\n_ = x\n}\n", documented, "cannot follow", nil},
		{"request assigned to another type", "var x any\nx = r\n_ = x\n}\n", documented, "cannot follow", nil},
		{"request to an interface", "injected.read(r)\n}\n", documented, "cannot follow", nil},
		{"nothing decoded", "}\n", documented, "does not decode", nil},
		{"undocumented", decode("struct{ A string }"), bare, "does not describe", nil},
		{"anonymous", decode("struct{ A string }"), documented, "name it", nil},
		{"stale entry", "}\n", bare, "remove it from the list", []string{"POST /api/v3/things"}},
		{"unknown entry", "}\n", bare, "no route in scope", []string{"POST /api/v3/gone"}},
	}
	for _, c := range cases {
		_, err := rewriteRequests(t, head+c.body, c.spec, apiScope(c.listed...))
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "POST /api/v3/") {
			t.Errorf("%s: err = %v, want %q naming the route", c.name, err, c.want)
		}
	}
	if _, err := rewriteRequests(t, head+"wired.check(r)\n}\n", bare, apiScope()); err != nil {
		t.Errorf("a field bound to a function the generator can open: %v", err)
	}
	named := head + "var body request\n_ = json.NewDecoder(r.Body).Decode(&body)\n}\ntype request struct{ A own }\n"
	if _, err := rewriteRequests(t, named, documented, apiScope()); err == nil || !strings.Contains(err.Error(), requestTypeMethod) {
		t.Errorf("custom decoder: err = %v, want a request for %s", err, requestTypeMethod)
	}
}

func TestRequestBodyStreamedByADeclaredFunctionIsListable(t *testing.T) {
	src := `package api
import (
	"io"
	"net/http"
)
type Router struct{ mux *http.ServeMux }
type wrap struct{ r io.Reader }
func (rt *Router) routes() { rt.mux.HandleFunc("POST /api/v3/things", rt.create) }
func (rt *Router) create(w http.ResponseWriter, r *http.Request) { stream(r) }

//webcontract:raw-body
func stream(r *http.Request) wrap { return wrap{r: r.Body} }
`
	spec := "openapi: 3.1.0\npaths:\n  /api/v3/things:\n    post:\n      responses: {}\n"
	if _, err := rewriteRequests(t, src, spec, apiScope("POST /api/v3/things")); err != nil {
		t.Fatal(err)
	}
	if _, err := rewriteRequests(t, src, spec, apiScope()); err == nil || !strings.Contains(err.Error(), "raw body") {
		t.Fatalf("err = %v, want the raw body named", err)
	}
}

func TestParseRequestTagRefusesUnknownWords(t *testing.T) {
	for _, raw := range []string{`api:"requried"`, `api:"max"`, `api:"required=1"`} {
		if _, err := parseRequestTag(raw, false); err == nil {
			t.Errorf("%s: accepted", raw)
		}
	}
	tag, err := parseRequestTag(`api:"required,pattern=^[a-z]{1,3}$"`, false)
	if err != nil || tag.values["pattern"] != "^[a-z]{1,3}$" {
		t.Fatalf("tag = %v, err = %v", tag.values, err)
	}
}
