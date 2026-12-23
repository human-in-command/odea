package webcontract

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

// fakeStd stands in for the standard-library packages the fixtures import: the
// renderer only reads their paths, names and method sets.
var fakeStd = map[string]string{
	"io": `package io
type Reader interface{ Read([]byte) (int, error) }
type ReadCloser interface {
	Reader
	Close() error
}
func LimitReader(r Reader, n int64) Reader { return r }
func ReadAll(r Reader) ([]byte, error) { return nil, nil }
`,
	"encoding/json": `package json
import "io"
type RawMessage []byte
type Decoder struct{}
func NewDecoder(r io.Reader) *Decoder { return nil }
func (d *Decoder) Decode(v any) error { return nil }
func Marshal(v any) ([]byte, error) { return nil, nil }
func Unmarshal(data []byte, v any) error { return nil }
`,
	"net/http": `package http
import "io"
type ResponseWriter interface{ Write([]byte) (int, error) }
type Request struct{ Body io.ReadCloser }
func MaxBytesReader(w ResponseWriter, r io.ReadCloser, n int64) io.ReadCloser { return r }
func (*Request) FormFile(key string) (int, error) { return 0, nil }
func (*Request) PathValue(name string) string { return "" }
type ServeMux struct{}
func (m *ServeMux) HandleFunc(pattern string, h func(ResponseWriter, *Request)) {}
func (m *ServeMux) Handle(pattern string, h any) {}
`,
	"time": `package time
type Time struct{ wall uint64 }
func (Time) MarshalJSON() ([]byte, error) { return nil, nil }
`,
}

type fakeImporter struct {
	fset *token.FileSet
	done map[string]*types.Package
}

func (f *fakeImporter) Import(path string) (*types.Package, error) {
	if p, ok := f.done[path]; ok {
		return p, nil
	}
	src, ok := fakeStd[path]
	if !ok {
		return nil, fmt.Errorf("no fake package %s", path)
	}
	file, err := parser.ParseFile(f.fset, path+".go", src, 0)
	if err != nil {
		return nil, err
	}
	pkg, err := (&types.Config{Importer: f}).Check(path, f.fset, []*ast.File{file}, nil)
	if err != nil {
		return nil, err
	}
	f.done[path] = pkg
	return pkg, nil
}

// fixture type-checks one source file as package odea/fixture/api.
func fixture(t *testing.T, src string) *Package {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "api.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	pkg, err := Check("odea/fixture/api", fset, []*ast.File{file}, &fakeImporter{fset: fset, done: map[string]*types.Package{}})
	if err != nil {
		t.Fatalf("check fixture: %v", err)
	}
	return pkg
}

const routesFixture = `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
type thing struct{ ID int64 ` + "`json:\"id\"`" + ` }
type other struct{ Name string ` + "`json:\"name\"`" + ` }
type errorBody struct{ Error string ` + "`json:\"error\"`" + ` }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func WriteError(w http.ResponseWriter, err error) { WriteJSON(w, 500, errorBody{}) }
func writeOK(w http.ResponseWriter, payload any) { WriteJSON(w, http200, payload) }
const http200 = 200
func (rt *Router) routes() {
	rt.mux.HandleFunc("GET /api/v3/things", rt.list)
	rt.mux.HandleFunc("GET /healthz", rt.list)
	rt.mux.HandleFunc("GET /api/v3/file", rt.file)
	for _, prefix := range []string{"/api/v3/a", "/api/v3/b"} {
		rt.mux.HandleFunc("POST "+prefix+"/{id}", rt.create)
	}
}
func (rt *Router) list(w http.ResponseWriter, r *http.Request) {
	if r == nil {
		WriteError(w, nil)
		return
	}
	WriteJSON(w, 400, errorBody{})
	writeOK(w, []thing{})
}
func (rt *Router) create(w http.ResponseWriter, r *http.Request) {
	if r == nil {
		WriteJSON(w, 201, thing{})
		return
	}
	rt.answer(w)
}
func (rt *Router) answer(w http.ResponseWriter) { WriteJSON(w, 200, &other{}) }
func (rt *Router) file(w http.ResponseWriter, r *http.Request) { w.Write(nil) }
`

func TestRoutesFollowRegistrationsToTheirSuccessTypes(t *testing.T) {
	routes, err := Routes(fixture(t, routesFixture), "/api/v3")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range routes {
		names := make([]string, 0, len(r.Types))
		for _, typ := range r.Types {
			names = append(names, types.TypeString(typ, (*types.Package).Name))
		}
		got[r.Pattern] = strings.Join(names, " | ")
	}
	want := map[string]string{
		"GET /api/v3/things":  "[]api.thing",
		"GET /api/v3/file":    "",
		"POST /api/v3/a/{id}": "*api.other | api.thing",
		"POST /api/v3/b/{id}": "*api.other | api.thing",
	}
	if len(got) != len(want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}
	for pattern, types := range want {
		if got[pattern] != types {
			t.Errorf("%s writes %q, want %q", pattern, got[pattern], types)
		}
	}
}

func TestRoutesRefuseAPatternTheyCannotCompute(t *testing.T) {
	src := `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
func (rt *Router) routes(p string) { rt.mux.HandleFunc("GET "+p, nil) }
`
	if _, err := Routes(fixture(t, src), "/api/v3"); err == nil || !strings.Contains(err.Error(), "not computable") {
		t.Fatalf("err = %v, want a pattern not computable", err)
	}
}

// generate renders the fixture route GET /api/v3/x, which writes reply{}.
func generate(t *testing.T, decls string) (string, error) {
	t.Helper()
	src := `package api
import (
	"net/http"
	"time"
)
var _ time.Time
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func (rt *Router) routes() { rt.mux.HandleFunc("GET /api/v3/x", rt.x) }
func (rt *Router) x(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, reply{}) }
` + decls
	return Generate(fixture(t, src), "/api/v3")
}

func TestGenerateFollowsEncodingJSONRules(t *testing.T) {
	out, err := generate(t, "type reply struct {\n"+
		"\tPlain    string            `json:\"plain\"`\n"+
		"\tPtr      *int              `json:\"ptr\"`\n"+
		"\tList     []string          `json:\"list\"`\n"+
		"\tBytes    []byte            `json:\"bytes\"`\n"+
		"\tTuple    [2]float64        `json:\"tuple\"`\n"+
		"\tDict     map[string]bool   `json:\"dict\"`\n"+
		"\tWhen     time.Time         `json:\"when\"`\n"+
		"\tGone     *string           `json:\"gone,omitempty\"`\n"+
		"\tEmpty    []int             `json:\"empty,omitempty\"`\n"+
		"\tZero     *int              `json:\"zero,omitzero\"`\n"+
		"\tQuoted   int64             `json:\"quoted,string\"`\n"+
		"\tLoose    any               `json:\"loose\"`\n"+
		"\tSkipped  int               `json:\"-\"`\n"+
		"\thidden   int\n"+
		"\tNoTag    bool\n"+
		"\tbase\n"+
		"\t*maybe\n"+
		"}\n"+
		"type base struct{ Inner int `json:\"inner\"` }\n"+
		"type maybe struct{ Late int `json:\"late\"` }\n")
	if err != nil {
		t.Fatal(err)
	}
	want := `export interface Reply {
  plain: string;
  ptr: number | null;
  list: string[] | null;
  bytes: string | null;
  tuple: [number, number];
  dict: Record<string, boolean> | null;
  when: string;
  gone?: string;
  empty?: number[];
  zero?: number;
  quoted: string;
  loose: Untyped;
  NoTag: boolean;
  inner: number;
  late?: number;
}`
	if !strings.Contains(out, want) {
		t.Fatalf("generated:\n%s\nwant it to contain:\n%s", out, want)
	}
	if !strings.Contains(out, "  'GET /api/v3/x': Reply;\n") {
		t.Fatalf("route table misses GET /api/v3/x:\n%s", out)
	}
}

func TestGenerateNamesClosedListsAndSealedUnions(t *testing.T) {
	out, err := generate(t, "type reply struct {\n"+
		"\tState state   `json:\"state\"`\n"+
		"\tItems []entry `json:\"items\"`\n"+
		"}\n"+
		"type state string\n"+
		"const (\n\tstateOpen state = \"open\"\n\tstateDone state = \"done\"\n)\n"+
		"type entry interface{ isEntry() }\n"+
		"type full struct{ ID int `json:\"id\"` }\n"+
		"type short struct{ N int `json:\"n\"` }\n"+
		"func (full) isEntry()  {}\n"+
		"func (short) isEntry() {}\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"export type State = 'done' | 'open';",
		"export type Entry = Full | Short;",
		"  items: Entry[] | null;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated file misses %q:\n%s", want, out)
		}
	}
}

func TestGenerateRequiresADeclaredShapeForACustomMarshaler(t *testing.T) {
	custom := "type reply struct{ V odd `json:\"v\"` }\n" +
		"type odd struct{}\n" +
		"func (odd) MarshalJSON() ([]byte, error) { return nil, nil }\n"
	if _, err := generate(t, custom); err == nil || !strings.Contains(err.Error(), declareMethod) {
		t.Fatalf("err = %v, want a request to declare %s", err, declareMethod)
	}
	out, err := generate(t, custom+"func (odd) WebContractType() string { return \"string | null\" }\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "  v: string | null;") {
		t.Fatalf("declared shape not used:\n%s", out)
	}
}

func TestGenerateGenericOptionalNull(t *testing.T) {
	src := "type opt[T any] struct{ set bool; v *T }\n" +
		"func (o opt[T]) IsZero() bool { return !o.set }\n" +
		"func (o opt[T]) MarshalJSON() ([]byte, error) { return nil, nil }\n" +
		"func (opt[T]) WebContractType() string { return \"%s | null\" }\n" +
		"type reply struct{ S opt[string] `json:\"s,omitzero\"`; N opt[int] `json:\"n,omitzero\"` }\n"
	out, err := generate(t, src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"  s?: string | null;", "  n?: number | null;"} {
		if !strings.Contains(out, want) {
			t.Fatalf("generic optionalNull missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateIsStableAndSorted(t *testing.T) {
	decls := "type reply struct{ B b `json:\"b\"`; A a `json:\"a\"` }\n" +
		"type b struct{ X int `json:\"x\"` }\n" +
		"type a struct{ Y int `json:\"y\"` }\n"
	first, err := generate(t, decls)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := generate(t, decls)
	if first != second {
		t.Fatal("two runs on the same types differ")
	}
	if strings.Index(first, "export interface A ") > strings.Index(first, "export interface B ") {
		t.Fatalf("declarations are not sorted by name:\n%s", first)
	}
}

func TestGenerateSealedInterfaceNullMarker(t *testing.T) {
	decls := "type entry interface{ isEntry() }\n" +
		"type full struct{ ID int `json:\"id\"` }\n" +
		"func (full) isEntry() {}\n" +
		"type reply struct{\n" +
		"  // null: nil when absent.\n" +
		"  Nullable entry `json:\"nullable\"`\n" +
		"  // null values are never sent here.\n" +
		"  NonNull entry `json:\"non_null\"`\n" +
		"}\n"
	out, err := generate(t, decls)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"  nullable: Entry | null;", "  non_null: Entry;"} {
		if !strings.Contains(out, want) {
			t.Fatalf("sealed interface null marker missing %q:\n%s", want, out)
		}
	}
}
func TestGenerateReadsAllFuncWithUntypedConstants(t *testing.T) {
	decls := "type reply struct{ S state `json:\"s\"` }\n" +
		"type state string\n" +
		"const (\n\tstateOpen = \"open\"\n\tstateDone = \"done\"\n)\n" +
		"func AllStates() []state { return []state{stateOpen, stateDone} }\n" +
		"func (s state) Valid() bool { return s == stateOpen || s == stateDone }\n"
	out, err := generate(t, decls)
	if err != nil {
		t.Fatal(err)
	}
	want := "export type State = 'done' | 'open';"
	if !strings.Contains(out, want) {
		t.Fatalf("generated file misses %q:\n%s", want, out)
	}
}

func TestGenerateFailsOnValidWithoutAllFunc(t *testing.T) {
	decls := "type reply struct{ S state `json:\"s\"` }\n" +
		"type state string\n" +
		"const stateOpen state = \"open\"\n" +
		"func (s state) Valid() bool { return s == stateOpen }\n"
	_, err := generate(t, decls)
	if err == nil || !strings.Contains(err.Error(), "has Valid() without an All...() list") {
		t.Fatalf("err = %v, want error for Valid() without All...() list", err)
	}
}

func TestGenerateReadsAllFuncWithCopyAndAppend(t *testing.T) {
	decls := "type reply struct{ E event `json:\"e\"` }\n" +
		"type base string\n" +
		"const baseA base = \"a\"\n" +
		"var allBase = []base{baseA}\n" +
		"func AllBases() []base {\n\tout := make([]base, len(allBase))\n\tcopy(out, allBase)\n\treturn out\n}\n" +
		"type event string\n" +
		"const eventLegacy event = \"legacy\"\n" +
		"var legacyEvents = []event{eventLegacy}\n" +
		"func AllEvents() []event {\n" +
		"\tbases := AllBases()\n" +
		"\tout := make([]event, 0, len(bases)+len(legacyEvents))\n" +
		"\tfor _, b := range bases {\n\t\tout = append(out, event(b))\n\t}\n" +
		"\tout = append(out, legacyEvents...)\n" +
		"\treturn out\n}\n" +
		"func (e event) Valid() bool { return true }\n"
	out, err := generate(t, decls)
	if err != nil {
		t.Fatal(err)
	}
	want := "export type Event = 'a' | 'legacy';"
	if !strings.Contains(out, want) {
		t.Fatalf("generated file misses %q:\n%s", want, out)
	}
}

func TestGenerateCrossPackageWebContractType(t *testing.T) {
	fset := token.NewFileSet()
	depSrc := "package shared\n" +
		"type Opt[T any] struct{ set bool; v *T }\n" +
		"func (o Opt[T]) IsZero() bool { return !o.set }\n" +
		"func (o Opt[T]) MarshalJSON() ([]byte, error) { return nil, nil }\n" +
		"func (Opt[T]) WebContractType() string { return \"%s | null\" }\n"
	depFile, err := parser.ParseFile(fset, "dep.go", depSrc, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	depPkg, err := Check("odea/fixture/shared", fset, []*ast.File{depFile}, nil)
	if err != nil {
		t.Fatal(err)
	}

	imp := &fakeImporter{fset: fset, done: map[string]*types.Package{"odea/fixture/shared": depPkg.Types}}
	apiSrc := `package api
import (
	"net/http"
	"odea/fixture/shared"
)
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
type reply struct{ S shared.Opt[string] ` + "`json:\"s,omitzero\"`" + ` }
func (rt *Router) handle(w http.ResponseWriter, _ *http.Request) { WriteJSON(w, 200, reply{}) }
func (rt *Router) routes() { rt.mux.HandleFunc("GET /api/v3/x", rt.handle) }
`
	apiFile, err := parser.ParseFile(fset, "api.go", apiSrc, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	apiPkg, err := Check("odea/fixture/api", fset, []*ast.File{apiFile}, imp)
	if err != nil {
		t.Fatal(err)
	}
	apiPkg.deps = map[string]*Package{"odea/fixture/shared": depPkg}

	out, err := Generate(apiPkg, "/api/v3")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "  s?: string | null;") {
		t.Fatalf("cross-package WebContractType not resolved:\n%s", out)
	}
}

// No route writes a live event: the catalog of the domain is declared anyway.
func TestGenerateDeclaresTheLiveEventCatalog(t *testing.T) {
	fset := token.NewFileSet()
	domainFile, err := parser.ParseFile(fset, "domain.go", "package domain\n"+
		"type Deleted struct{ ID int64 `json:\"id\"` }\n"+
		"type LiveEvents struct{ Deleted Deleted `json:\"thing.deleted\"` }\n", parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	domainPkg, err := Check("odea/fixture/domain", fset, []*ast.File{domainFile}, nil)
	if err != nil {
		t.Fatal(err)
	}
	apiFile, err := parser.ParseFile(fset, "api.go", "package api\nimport \"odea/fixture/domain\"\nvar _ domain.Deleted\n", parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	imp := &fakeImporter{fset: fset, done: map[string]*types.Package{"odea/fixture/domain": domainPkg.Types}}
	apiPkg, err := Check("odea/fixture/api", fset, []*ast.File{apiFile}, imp)
	if err != nil {
		t.Fatal(err)
	}
	apiPkg.deps = map[string]*Package{"odea/fixture/domain": domainPkg}

	out, err := Generate(apiPkg, "/api/v3")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "\"thing.deleted\": DomainDeleted;") && !strings.Contains(out, "'thing.deleted': DomainDeleted;") {
		t.Fatalf("live event catalog not declared:\n%s", out)
	}
}

func TestRoutesAndGenerateAcrossChildHTTPSubpackages(t *testing.T) {
	httpxFset := token.NewFileSet()
	httpxSrc := `package httpx
import "net/http"
type errorBody struct{ Error string ` + "`json:\"error\"`" + ` }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func WriteError(w http.ResponseWriter, err error) { WriteJSON(w, 500, errorBody{}) }
func SendOK(w http.ResponseWriter, payload any) { WriteJSON(w, 200, payload) }
`
	httpxFile, err := parser.ParseFile(httpxFset, "httpx.go", httpxSrc, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	sharedStd := map[string]*types.Package{}
	httpxImp := &fakeImporter{fset: httpxFset, done: sharedStd}
	httpxPkg, err := Check("odea/fixture/api/httpx", httpxFset, []*ast.File{httpxFile}, httpxImp)
	if err != nil {
		t.Fatal(err)
	}
	sharedStd["odea/fixture/api/httpx"] = httpxPkg.Types

	childFset := token.NewFileSet()
	childSrc := `package incidents
import (
	"net/http"
	"odea/fixture/api/httpx"
)
type detail interface{ isDetail() }
type noteDetail struct{ Note string ` + "`json:\"note\"`" + ` }
func (noteDetail) isDetail() {}
type Incident struct {
	ID int64 ` + "`json:\"id\"`" + `
	// null: nil when absent.
	Detail detail ` + "`json:\"detail\"`" + `
	// exception: external provider status label.
	Status string ` + "`json:\"status\"`" + `
}
type Created struct{ Kind string ` + "`json:\"kind\"`" + ` }
type Handler struct{}
func Register(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("GET /api/v3/incidents/{id}", h.list)
	mux.HandleFunc("POST /api/v3/incidents", h.create)
}
func parsePositiveID(s string) (int64, error) { return 0, nil }
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	if _, err := parsePositiveID(r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, 200, []Incident{})
}
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	httpx.SendOK(w, Created{})
}
`
	childFile, err := parser.ParseFile(childFset, "incidents.go", childSrc, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	childImp := &fakeImporter{fset: childFset, done: sharedStd}
	childPkg, err := Check("odea/fixture/api/incidents", childFset, []*ast.File{childFile}, childImp)
	if err != nil {
		t.Fatal(err)
	}
	sharedStd["odea/fixture/api/incidents"] = childPkg.Types

	rootFset := token.NewFileSet()
	rootSrc := `package api
import (
	"net/http"
	"odea/fixture/api/httpx"
	"odea/fixture/api/incidents"
)
type Router struct{ mux *http.ServeMux }
type RootHealth struct{ OK bool ` + "`json:\"ok\"`" + ` }
func (rt *Router) routes() {
	incidents.Register(rt.mux, nil)
	rt.mux.HandleFunc("GET /api/v3/root", rt.root)
}
func (rt *Router) root(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, 200, RootHealth{})
}
`
	rootFile, err := parser.ParseFile(rootFset, "root.go", rootSrc, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	rootImp := &fakeImporter{fset: rootFset, done: sharedStd}
	rootPkg, err := Check("odea/fixture/api", rootFset, []*ast.File{rootFile}, rootImp)
	if err != nil {
		t.Fatal(err)
	}
	rootPkg.deps = map[string]*Package{
		"odea/fixture/api/httpx":     httpxPkg,
		"odea/fixture/api/incidents": childPkg,
	}

	routes, err := Routes(rootPkg, "/api/v3")
	if err != nil {
		t.Fatalf("Routes: %v", err)
	}
	if len(routes) != 3 {
		t.Fatalf("len(routes) = %d, want 3 (%v)", len(routes), routes)
	}
	if routes[0].Pattern != "GET /api/v3/incidents/{id}" || len(routes[0].PathParams) != 1 || routes[0].PathParams[0].Type != "integer" {
		t.Fatalf("unexpected child route 0: %+v", routes[0])
	}

	out, err := Generate(rootPkg, "/api/v3")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, want := range []string{
		"'GET /api/v3/incidents/{id}': IncidentsIncident[] | null;",
		"'POST /api/v3/incidents': IncidentsCreated;",
		"'GET /api/v3/root': RootHealth;",
		"detail: IncidentsDetail | null;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated output missing %q:\n%s", want, out)
		}
	}

	closedFields, err := ClosedListStringFields(rootPkg, "/api/v3")
	if err != nil {
		t.Fatalf("ClosedListStringFields: %v", err)
	}
	if len(closedFields) != 1 || closedFields[0].File != "incidents.go" || closedFields[0].Field != "kind" {
		t.Fatalf("ClosedListStringFields = %v, want single finding for incidents.go kind", closedFields)
	}

	baseSpec := "openapi: 3.1.0\npaths:\n  /api/v3/incidents/existing:\n    get:\n      operationId: get_existing_incident\n      tags: [incidents]\n      security:\n        - MachineToken: []\n      responses:\n        '200':\n          description: ok\n  /api/v3/root:\n    get:\n      operationId: get_root\n      tags: [health]\n      security:\n        - MachineToken: []\n      responses:\n        '200':\n          description: ok\n"
	updatedSpec, err := RewriteOpenAPI(rootPkg, "/api/v3", []byte(baseSpec))
	if err != nil {
		t.Fatalf("RewriteOpenAPI: %v", err)
	}
	specText := string(updatedSpec)
	for _, want := range []string{"/api/v3/incidents/{id}:", "/api/v3/incidents:", "IncidentsIncident:"} {
		if !strings.Contains(specText, want) {
			t.Errorf("RewriteOpenAPI output missing %q:\n%s", want, specText)
		}
	}
}
