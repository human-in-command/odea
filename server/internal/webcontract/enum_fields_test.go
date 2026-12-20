package webcontract

import (
	"strings"
	"testing"
)

func TestPlainEnumFieldsFixture(t *testing.T) {
	src := `package api
import "net/http"
type State string
type Router struct{ mux *http.ServeMux }
type item struct {
	Plain  string   ` + "`json:\"plain\"`" + `
	Typed  State    ` + "`json:\"typed\"`" + `
	Free   string   ` + "`json:\"free\"`" + `
	List   []string ` + "`json:\"list\"`" + `
}
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func (rt *Router) routes() { rt.mux.HandleFunc("GET /api/v3/items", rt.get) }
func (rt *Router) get(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, item{}) }
`
	yamlSpec := `
paths:
  /api/v3/items:
    get:
      responses:
        '200':
          content:
            application/json:
              schema:
                type: object
                properties:
                  plain: {type: string, enum: [a, b]}
                  typed: {type: string, enum: [a, b]}
                  free: {type: string}
                  list: {type: array, items: {type: string, enum: [x, y]}}
`
	spec, err := ReadSpec([]byte(yamlSpec))
	if err != nil {
		t.Fatal(err)
	}
	got, err := PlainEnumFields(fixture(t, src), "/api/v3", spec)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, f := range got {
		lines = append(lines, f.Path)
	}
	if strings.Join(lines, ",") != "$.plain,$.list" {
		t.Fatalf("got %v, want [$.plain $.list]", lines)
	}
}
