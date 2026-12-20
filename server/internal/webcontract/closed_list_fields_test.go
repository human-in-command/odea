package webcontract

import (
	"strings"
	"testing"
)

func TestClosedListStringFieldsFixture(t *testing.T) {
	src := `package api
import "net/http"
type State string
type Router struct{ mux *http.ServeMux }
type singleResp struct {
	Typed State  ` + "`json:\"state\"`" + `
	// exception: open choice key authored by user.
	Explained string ` + "`json:\"status\"`" + `
	Free      string ` + "`json:\"title\"`" + `
}
type multiA struct {
	Kind string ` + "`json:\"kind\"`" + `
}
type multiB struct {
	Level *string ` + "`json:\"level\"`" + `
}
func WriteJSON(w http.ResponseWriter, status int, payload any) {}
func (rt *Router) routes() {
	rt.mux.HandleFunc("GET /api/v3/single", rt.single)
	rt.mux.HandleFunc("POST /api/v3/multi", rt.multi)
}
func (rt *Router) single(w http.ResponseWriter, r *http.Request) { WriteJSON(w, 200, singleResp{}) }
func (rt *Router) multi(w http.ResponseWriter, r *http.Request) {
	if r != nil {
		WriteJSON(w, 200, multiA{})
		return
	}
	WriteJSON(w, 200, multiB{})
}
`
	got, err := ClosedListStringFields(fixture(t, src), "/api/v3")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range got {
		paths = append(paths, f.Route+" "+f.Path)
	}
	want := "POST /api/v3/multi $.kind,POST /api/v3/multi $.level"
	if strings.Join(paths, ",") != want {
		t.Fatalf("got %v, want [%s]", paths, want)
	}
}
