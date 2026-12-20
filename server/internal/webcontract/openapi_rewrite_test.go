package webcontract

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	yaml "go.yaml.in/yaml/v3"
)

func TestRoutesTracksExact2xxStatusCodesAndFailsOnDynamicStatus(t *testing.T) {
	src := `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
type createdJSON struct{ ID int64 ` + "`json:\"id\"`" + ` }
type okJSON struct{ OK bool ` + "`json:\"ok\"`" + ` }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func (rt *Router) routes() {
	rt.mux.HandleFunc("POST /api/v3/items", rt.create)
	rt.mux.HandleFunc("GET /api/v3/health", rt.health)
}
func (rt *Router) create(w http.ResponseWriter, r *http.Request) {
	status := 201
	if r == nil {
		status = 200
	}
	WriteJSON(w, status, createdJSON{})
}
func (rt *Router) health(w http.ResponseWriter, r *http.Request) {
	httpStatus := 200
	if r == nil {
		httpStatus = 503
	}
	WriteJSON(w, httpStatus, okJSON{})
}
`
	routes, err := Routes(fixture(t, src), "/api/v3")
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 2 {
		t.Fatalf("got %d routes, want 2", len(routes))
	}
	if got := routes[0].Responses; len(got) != 1 || got[0].Status != 200 {
		t.Fatalf("GET /api/v3/health responses = %+v, want single 200 (503 ignored)", got)
	}
	if got := routes[1].Responses; len(got) != 2 || got[0].Status != 200 || got[1].Status != 201 {
		t.Fatalf("POST /api/v3/items responses = %+v, want 200 and 201", got)
	}

	dynamicSrc := `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func dynamicCode() int { return 200 }
func (rt *Router) routes() { rt.mux.HandleFunc("GET /api/v3/bad", rt.bad) }
func (rt *Router) bad(w http.ResponseWriter, r *http.Request) { WriteJSON(w, dynamicCode(), struct{}{}) }
`
	if _, err := Routes(fixture(t, dynamicSrc), "/api/v3"); err == nil || !strings.Contains(err.Error(), "GET /api/v3/bad") {
		t.Fatalf("err = %v, want failure naming GET /api/v3/bad", err)
	}
}

const rewriteFixtureGo = `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}

type itemState string
const (
	itemOpen itemState = "open"
	itemDone itemState = "done"
)

// itemChild is a nested child object.
type itemChild struct {
	Label string ` + "`json:\"label\"`" + `
}

type itemReply struct {
	// Primary identifier.
	//go:generate echo ignored
	//tool:directive ignored
	// exception: internal marker not emitted.
	// null: nil when absent.
	ID int64 ` + "`json:\"id\"`" + `
	// Current lifecycle state.
	State  itemState  ` + "`json:\"state\"`" + `
	Note   *string    ` + "`json:\"note\"`" + `
	Child  *itemChild ` + "`json:\"child\"`" + `
	Tags   []string   ` + "`json:\"tags,omitempty\"`" + `
}

type addedReply struct {
	OK bool ` + "`json:\"ok\"`" + `
}

func (rt *Router) routes() {
	rt.mux.HandleFunc("POST /api/v3/zeta", rt.zeta)
	rt.mux.HandleFunc("POST /api/v3/alpha/{id}/{slug}", rt.added)
	rt.mux.HandleFunc("GET /api/v3/alpha", rt.alpha)
	rt.mux.HandleFunc("GET /api/v3/file", rt.file)
}
func parsePositiveID(raw, field string) (int64, error) { return 1, nil }
func (rt *Router) zeta(w http.ResponseWriter, r *http.Request)  { WriteJSON(w, 201, itemReply{}) }
func (rt *Router) added(w http.ResponseWriter, r *http.Request) {
	_, _ = parsePositiveID(r.PathValue("id"), "id")
	_ = r.PathValue("slug")
	WriteJSON(w, 200, addedReply{})
}
func (rt *Router) alpha(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, itemReply{}) }
func (rt *Router) file(w http.ResponseWriter, r *http.Request)  { w.Write(nil) }
`

const rewriteFixtureSpec = `openapi: 3.1.0
info:
  title: Test API
  version: 1.0.0
x-odea-custom: kept
paths:
  /api/v3/zeta:
    post:
      operationId: post_zeta
      summary: Create zeta
      description: Hand-written zeta description
      security:
        - MachineToken: []
          SessionHeader: []
      parameters:
        - name: dry_run
          in: query
          schema:
            type: boolean
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/ZetaInput'
      responses:
        '200':
          description: Custom 200 text
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/StaleResponse'
        4XX:
          description: Refusal
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/ErrorResponse'
  /api/v3/alpha:
    get:
      operationId: get_alpha
      summary: Get alpha
      security:
        - MachineToken: []
          SessionHeader: []
      responses:
        '200':
          description: Successful response
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/StaleResponse'
  /api/v3/file:
    get:
      operationId: get_file
      summary: Download file
      security: []
      responses:
        '200':
          description: Binary file
components:
  schemas:
    ErrorResponse:
      type: object
      properties:
        error:
          type: string
    ZetaInput:
      type: object
      properties:
        name:
          type: string
    StaleResponse:
      type: object
      properties:
        dead:
          type: string
`

func TestRewriteOpenAPIRewrites2xxAndPreservesHandWrittenSections(t *testing.T) {
	pkg := fixture(t, rewriteFixtureGo)
	out, err := RewriteOpenAPI(pkg, "/api/v3", []byte(rewriteFixtureSpec))
	if err != nil {
		t.Fatalf("RewriteOpenAPI: %v", err)
	}
	// Must be idempotent on second pass.
	second, err := RewriteOpenAPI(pkg, "/api/v3", out)
	if err != nil {
		t.Fatalf("second RewriteOpenAPI: %v", err)
	}
	if !bytes.Equal(out, second) {
		t.Fatalf("RewriteOpenAPI is not idempotent:\nfirst:\n%s\nsecond:\n%s", out, second)
	}

	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["x-odea-custom"] != "kept" {
		t.Errorf("x-odea-custom lost: %v", doc["x-odea-custom"])
	}

	// Verify existing path order preserved (/api/v3/zeta stays before /api/v3/alpha)
	// and /api/v3/alpha/added inserted right after its neighbor /api/v3/alpha.
	text := string(out)
	zetaIdx := strings.Index(text, "/api/v3/zeta:")
	alphaIdx := strings.Index(text, "/api/v3/alpha:")
	addedIdx := strings.Index(text, "/api/v3/alpha/{id}/{slug}:")
	fileIdx := strings.Index(text, "/api/v3/file:")
	if zetaIdx >= alphaIdx || alphaIdx >= addedIdx || addedIdx >= fileIdx {
		t.Fatalf("unexpected path order (zeta=%d, alpha=%d, added=%d, file=%d):\n%s", zetaIdx, alphaIdx, addedIdx, fileIdx, text)
	}

	// Verify inserted operation got path parameters (integer + string) and neighbor security.
	addedOp := doc["paths"].(map[string]any)["/api/v3/alpha/{id}/{slug}"].(map[string]any)["post"].(map[string]any)
	params, _ := addedOp["parameters"].([]any)
	if len(params) != 2 {
		t.Fatalf("added parameters = %v, want 2", params)
	}
	p0 := params[0].(map[string]any)
	p1 := params[1].(map[string]any)
	if p0["name"] != "id" || p0["in"] != "path" || p0["required"] != true || p0["schema"].(map[string]any)["type"] != "integer" {
		t.Errorf("first path param = %v, want integer id", p0)
	}
	if p1["name"] != "slug" || p1["in"] != "path" || p1["required"] != true || p1["schema"].(map[string]any)["type"] != "string" {
		t.Errorf("second path param = %v, want string slug", p1)
	}
	sec, _ := addedOp["security"].([]any)
	if len(sec) != 1 || sec[0].(map[string]any)["MachineToken"] == nil {
		t.Errorf("added security = %v, want neighbor default", addedOp["security"])
	}
	refusal, _ := addedOp["responses"].(map[string]any)["4XX"].(map[string]any)
	if refusal["description"] != "Domain or validation refusal" ||
		refusal["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)["$ref"] != "#/components/schemas/ErrorResponse" {
		t.Errorf("added 4XX = %v, want the ErrorResponse refusal block", refusal)
	}

	// Verify StaleResponse pruned while ErrorResponse and ZetaInput remain.
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	if _, ok := schemas["StaleResponse"]; ok {
		t.Error("StaleResponse should be pruned")
	}
	for _, want := range []string{"ErrorResponse", "ZetaInput", "AddedReply", "ItemChild", "ItemReply"} {
		if _, ok := schemas[want]; !ok {
			t.Errorf("missing schema %s", want)
		}
	}

	// Verify descriptions migrated from Go comments and internal markers stripped.
	itemChild := schemas["ItemChild"].(map[string]any)
	if itemChild["description"] != "itemChild is a nested child object." {
		t.Errorf("ItemChild description = %v", itemChild["description"])
	}
	itemProps := schemas["ItemReply"].(map[string]any)["properties"].(map[string]any)
	idProp := itemProps["id"].(map[string]any)
	if idProp["description"] != "Primary identifier." {
		t.Errorf("ItemReply.id description = %v", idProp["description"])
	}
	if strings.Contains(text, "internal marker") {
		t.Error("directive marker line leaked into OpenAPI description")
	}

	// Verify zeta got 201 (replacing 200), kept requestBody, parameters, summary, description, 4XX.
	zetaPost := doc["paths"].(map[string]any)["/api/v3/zeta"].(map[string]any)["post"].(map[string]any)
	if zetaPost["summary"] != "Create zeta" || zetaPost["description"] != "Hand-written zeta description" {
		t.Errorf("zeta summary/description altered: %v / %v", zetaPost["summary"], zetaPost["description"])
	}
	if _, hasReq := zetaPost["requestBody"]; !hasReq {
		t.Error("zeta requestBody lost")
	}
	zetaResps := zetaPost["responses"].(map[string]any)
	if _, has200 := zetaResps["200"]; has200 {
		t.Error("zeta stale 200 should be replaced by 201")
	}
	if _, has201 := zetaResps["201"]; !has201 {
		t.Error("zeta missing 201 response")
	}
	if _, has4xx := zetaResps["4XX"]; !has4xx {
		t.Error("zeta 4XX refusal lost")
	}
}

func TestRewriteOpenAPIHandlesClosedListsSealedUnionsAndWebContractType(t *testing.T) {
	src := `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}

type eventIface interface{ isEvent() }
type pingEvent struct{ Kind string ` + "`json:\"kind\"`" + ` }
func (pingEvent) isEvent() {}

type rawEvent []byte
func (rawEvent) WebContractAs() eventIface { return nil }

type optNull[T any] struct{ set bool; v *T }
func (optNull[T]) WebContractType() string { return "%s | null" }

type tuplePoint struct{ X, Y float64 }
func (tuplePoint) WebContractType() string { return "[number, number]" }

type cardA struct{ ID int ` + "`json:\"id\"`" + ` }
type cardB struct{ Name string ` + "`json:\"name\"`" + ` }
type cardUnion struct{}
func (cardUnion) WebContractType() string { return "CardA | CardB" }

type replyJSON struct {
	Event  rawEvent         ` + "`json:\"event,omitempty\"`" + `
	Opt    optNull[string]  ` + "`json:\"opt,omitzero\"`" + `
	Point  tuplePoint       ` + "`json:\"point\"`" + `
	Cards  []cardUnion      ` + "`json:\"cards\"`" + `
	Sealed eventIface       ` + "`json:\"sealed\"`" + `
	// null: nil when unset.
	NullableSealed eventIface ` + "`json:\"nullable_sealed\"`" + `
}

func (rt *Router) routes() {
	rt.mux.HandleFunc("GET /api/v3/events", rt.events)
	rt.mux.HandleFunc("GET /api/v3/multi", rt.multi)
}
func (rt *Router) events(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, replyJSON{}) }
func (rt *Router) multi(w http.ResponseWriter, r *http.Request) {
	if r == nil {
		WriteJSON(w, 200, cardA{})
		return
	}
	WriteJSON(w, 200, &cardA{})
}
`
	pkg := fixture(t, src)
	baseSpec := `openapi: 3.1.0
paths:
  /api/v3/events:
    get:
      operationId: get_events
      tags: [agents]
      security:
        - MachineToken: []
      responses:
        '200':
          description: ok
  /api/v3/multi:
    get:
      operationId: get_multi
      tags: [agents]
      security:
        - MachineToken: []
      responses:
        '200':
          description: ok
`
	out, err := RewriteOpenAPI(pkg, "/api/v3", []byte(baseSpec))
	if err != nil {
		t.Fatalf("RewriteOpenAPI: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	for _, want := range []string{"EventData", "UnknownEventData", "PingEvent", "CardA", "CardB", "ReplyJSON"} {
		if _, ok := schemas[want]; !ok {
			t.Errorf("missing component schema %s", want)
		}
	}
	// /api/v3/multi writes cardA and *cardA -> collapsed into anyOf [$ref CardA, null] without duplicate branches.
	multiSchema := doc["paths"].(map[string]any)["/api/v3/multi"].(map[string]any)["get"].(map[string]any)["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
	branches, _ := multiSchema["anyOf"].([]any)
	if len(branches) != 2 {
		t.Fatalf("/api/v3/multi schema = %v, want 2-branch anyOf (CardA | null)", multiSchema)
	}
}

func TestRewriteOpenAPIFailsOnMissingParamTypeAmbiguousSecurityAndDuplicateOperationID(t *testing.T) {
	// 1. Path parameter unread by handler fails naming the route.
	missingParamGo := `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func (rt *Router) routes() {
	rt.mux.HandleFunc("GET /api/v3/items", rt.ok)
	rt.mux.HandleFunc("GET /api/v3/items/{item_id}", rt.missingParam)
}
func (rt *Router) ok(w http.ResponseWriter, r *http.Request)           { WriteJSON(w, 200, struct{}{}) }
func (rt *Router) missingParam(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, struct{}{}) }
`
	neighborSpec := `openapi: 3.1.0
paths:
  /api/v3/items:
    get:
      operationId: get_items
      tags: [agents]
      security:
        - MachineToken: []
      responses: {}
`
	if _, err := RewriteOpenAPI(fixture(t, missingParamGo), "/api/v3", []byte(neighborSpec)); err == nil || !strings.Contains(err.Error(), "GET /api/v3/items/{item_id}") {
		t.Fatalf("missing param err = %v, want error naming GET /api/v3/items/{item_id}", err)
	}

	// 2. Tied / missing neighbor security fails naming the route.
	simpleGo := `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func (rt *Router) routes() { rt.mux.HandleFunc("GET /api/v3/items/new", rt.ok) }
func (rt *Router) ok(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, struct{}{}) }
`
	tiedSpec := `openapi: 3.1.0
paths:
  /api/v3/items/a:
    get:
      operationId: get_items_a
      tags: [agents]
      security:
        - MachineToken: []
      responses: {}
  /api/v3/items/b:
    get:
      operationId: get_items_b
      tags: [agents]
      security: []
      responses: {}
`
	if _, err := RewriteOpenAPI(fixture(t, simpleGo), "/api/v3", []byte(tiedSpec)); err == nil || !strings.Contains(err.Error(), "GET /api/v3/items/new") {
		t.Fatalf("tied security err = %v, want error naming GET /api/v3/items/new", err)
	}

	// 3. Disagreement among 3 + 1 neighboring routes fails naming the route.
	split31Spec := `openapi: 3.1.0
paths:
  /api/v3/items/a:
    get:
      operationId: get_items_a
      tags: [agents]
      security:
        - MachineToken: []
      responses: {}
  /api/v3/items/b:
    get:
      operationId: get_items_b
      tags: [agents]
      security:
        - MachineToken: []
      responses: {}
  /api/v3/items/c:
    get:
      operationId: get_items_c
      tags: [agents]
      security:
        - MachineToken: []
      responses: {}
  /api/v3/items/d:
    get:
      operationId: get_items_d
      tags: [agents]
      security: []
      responses: {}
`
	if _, err := RewriteOpenAPI(fixture(t, simpleGo), "/api/v3", []byte(split31Spec)); err == nil || !strings.Contains(err.Error(), "GET /api/v3/items/new") {
		t.Fatalf("3+1 split security err = %v, want error naming GET /api/v3/items/new", err)
	}

	// 4. Duplicate operationId fails naming the route and operationId.
	dupIDSpec := `openapi: 3.1.0
paths:
  /api/v3/items/existing:
    get:
      operationId: get_items_new
      tags: [agents]
      security:
        - MachineToken: []
      responses: {}
`
	if _, err := RewriteOpenAPI(fixture(t, simpleGo), "/api/v3", []byte(dupIDSpec)); err == nil || !strings.Contains(err.Error(), "get_items_new") || !strings.Contains(err.Error(), "GET /api/v3/items/new") {
		t.Fatalf("duplicate operationId err = %v, want error naming get_items_new and route", err)
	}
}

func TestRewriteOpenAPIPathParamEmptinessCheck(t *testing.T) {
	src := `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func parsePositiveID(raw, field string) (int64, error) { return 1, nil }
func (rt *Router) routes() {
	rt.mux.HandleFunc("GET /api/v3/items/{id}/named/{name}", rt.getNamed)
}
func (rt *Router) getNamed(w http.ResponseWriter, r *http.Request) {
	rawID := r.PathValue("id")
	if rawID != "" {
		_, _ = parsePositiveID(rawID, "id")
	}
	name := r.PathValue("name")
	if name == "" {
		return
	}
	WriteJSON(w, 200, struct{}{})
}
`
	baseSpec := `openapi: 3.1.0
paths:
  /api/v3/items:
    get:
      operationId: get_items
      tags: [agents]
      security:
        - MachineToken: []
      responses:
        '200':
          description: ok
`
	out, err := RewriteOpenAPI(fixture(t, src), "/api/v3", []byte(baseSpec))
	if err != nil {
		t.Fatalf("RewriteOpenAPI: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	op := doc["paths"].(map[string]any)["/api/v3/items/{id}/named/{name}"].(map[string]any)["get"].(map[string]any)
	params, _ := op["parameters"].([]any)
	if len(params) != 2 {
		t.Fatalf("parameters = %v, want 2", params)
	}
	p0 := params[0].(map[string]any)
	p1 := params[1].(map[string]any)
	if p0["name"] != "id" || p0["schema"].(map[string]any)["type"] != "integer" {
		t.Errorf("id param = %v, want integer", p0)
	}
	if p1["name"] != "name" || p1["schema"].(map[string]any)["type"] != "string" {
		t.Errorf("name param = %v, want string (emptiness check alone is not integer)", p1)
	}
}

func TestCleanDocCommentStripsAttachedDirectivesAndRepoMarkers(t *testing.T) {
	src := `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
type docReply struct {
	//go:generate mockgen
	//tool:suppress reason
	//exception_without_space
	// exception: open choice key.
	// null: nil when unset.
	// odea-webcontract: internal hint.
	// typecheck-ceiling: internal ceiling.
	// JSON: encoded as object.
	// Second sentence.
	Payload string ` + "`json:\"payload\"`" + `
}
func (rt *Router) routes() { rt.mux.HandleFunc("GET /api/v3/doc", rt.doc) }
func (rt *Router) doc(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, docReply{}) }
`
	baseSpec := `openapi: 3.1.0
paths:
  /api/v3/doc:
    get:
      operationId: get_doc
      tags: [agents]
      security:
        - MachineToken: []
      responses:
        '200':
          description: ok
`
	out, err := RewriteOpenAPI(fixture(t, src), "/api/v3", []byte(baseSpec))
	if err != nil {
		t.Fatalf("RewriteOpenAPI: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	props := schemas["DocReply"].(map[string]any)["properties"].(map[string]any)
	got := props["payload"].(map[string]any)["description"]
	want := "JSON: encoded as object. Second sentence."
	if got != want {
		t.Fatalf("payload description = %q, want %q", got, want)
	}
}

func TestFieldDocsDoNotCollideAcrossPackageFileSets(t *testing.T) {
	apiSrc := `package api
import (
	"net/http"
	"odea/fixture/shared"
)
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
type reply struct {
	Info  shared.Info ` + "`json:\"info\"`" + `
	// Own doc.
	Own   string      ` + "`json:\"own\"`" + `
	Plain string      ` + "`json:\"plain\"`" + `
}
func (rt *Router) routes() { rt.mux.HandleFunc("GET /api/v3/test", rt.handle) }
func (rt *Router) handle(w http.ResponseWriter, _ *http.Request) { WriteJSON(w, 200, reply{}) }
`
	apiFset := token.NewFileSet()
	apiFile, err := parser.ParseFile(apiFset, "api.go", apiSrc, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	plainOffset := strings.Index(apiSrc, "Plain string")

	depPrefix := "package shared\ntype Info struct {\n\t// Shared field doc that must not leak.\n"
	padLen := plainOffset - len(depPrefix)
	if padLen < 1 {
		t.Fatalf("unexpected negative padLen: %d", padLen)
	}
	depSrc := depPrefix + strings.Repeat(" ", padLen) + "Secret string `json:\"secret\"`\n}\n"

	depFset := token.NewFileSet()
	depFile, err := parser.ParseFile(depFset, "dep.go", depSrc, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	depPkg, err := Check("odea/fixture/shared", depFset, []*ast.File{depFile}, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Verify the two fields share the exact same raw token.Pos across FileSets.
	if gotDepPos, gotApiPos := depPkg.Types.Scope().Lookup("Info").Type().Underlying().(*types.Struct).Field(0).Pos(),
		apiFset.File(apiFile.Pos()).Pos(plainOffset); gotDepPos != gotApiPos {
		t.Fatalf("expected colliding token.Pos, got dep=%d api=%d", gotDepPos, gotApiPos)
	}

	imp := &fakeImporter{fset: apiFset, done: map[string]*types.Package{"odea/fixture/shared": depPkg.Types}}
	apiPkg, err := Check("odea/fixture/api", apiFset, []*ast.File{apiFile}, imp)
	if err != nil {
		t.Fatal(err)
	}
	apiPkg.deps = map[string]*Package{"odea/fixture/shared": depPkg}

	baseSpec := `openapi: 3.1.0
paths:
  /api/v3/test:
    get:
      operationId: get_test
      tags: [agents]
      security:
        - MachineToken: []
      responses:
        '200':
          description: ok
`
	out, err := RewriteOpenAPI(apiPkg, "/api/v3", []byte(baseSpec))
	if err != nil {
		t.Fatalf("RewriteOpenAPI: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	props := schemas["Reply"].(map[string]any)["properties"].(map[string]any)
	if got := props["own"].(map[string]any)["description"]; got != "Own doc." {
		t.Fatalf("own description = %v, want %q", got, "Own doc.")
	}
	if got, hasDesc := props["plain"].(map[string]any)["description"]; hasDesc {
		t.Fatalf("plain unexpectedly got description %q from another package's FileSet", got)
	}
}
