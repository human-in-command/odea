package webcontract

import (
	"bytes"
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
	// exception: internal marker not emitted.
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
	rt.mux.HandleFunc("POST /api/v3/alpha/added", rt.added)
	rt.mux.HandleFunc("GET /api/v3/alpha", rt.alpha)
	rt.mux.HandleFunc("GET /api/v3/file", rt.file)
}
func (rt *Router) zeta(w http.ResponseWriter, r *http.Request)  { WriteJSON(w, 201, itemReply{}) }
func (rt *Router) added(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, addedReply{}) }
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
	addedIdx := strings.Index(text, "/api/v3/alpha/added:")
	fileIdx := strings.Index(text, "/api/v3/file:")
	if zetaIdx >= alphaIdx || alphaIdx >= addedIdx || addedIdx >= fileIdx {
		t.Fatalf("unexpected path order (zeta=%d, alpha=%d, added=%d, file=%d):\n%s", zetaIdx, alphaIdx, addedIdx, fileIdx, text)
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
	out, err := RewriteOpenAPI(pkg, "/api/v3", []byte("openapi: 3.1.0\npaths: {}\n"))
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
