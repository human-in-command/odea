package webcontract

import (
	"strings"
	"testing"
)

func TestADeclaredShapeMayNameAWord(t *testing.T) {
	pkg := fixture(t, `package api
import "net/http"
type Router struct{ mux *http.ServeMux }
func WriteJSON(w http.ResponseWriter, status int, payload any) {}

type count struct{ most int }
func (count) WebContractType() string { return "number | 'unlimited'" }
func (*count) UnmarshalJSON([]byte) error { return nil }
func (*count) OpenAPIRequestType() string { return "integer|string" }

type seatBody struct {
	HeldBy count `+"`json:\"held_by\"`"+`
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error { return nil }

func (rt *Router) routes() { rt.mux.HandleFunc("POST /api/v3/seats", rt.create) }
func (rt *Router) create(w http.ResponseWriter, r *http.Request) {
	var body seatBody
	_ = decodeJSON(w, r, &body)
	WriteJSON(w, 200, body)
}
`)
	builder := newOpenAPISchemaBuilder(pkg)
	shape, nullable := builder.parseTSExpr("number | 'unlimited'")
	written := marshalNodeKey(shape)
	if nullable || len(builder.errs) != 0 || !strings.Contains(written, "unlimited") || !strings.Contains(written, "number") {
		t.Errorf("answer shape = %s, %v", written, builder.errs)
	}
	if builder.parseTSExpr("'two words'"); len(builder.errs) != 1 {
		t.Errorf("errors on a malformed word = %v", builder.errs)
	}
	requests := newRequestBuilder(pkg)
	body, _ := requests.typeValue("held_by", requests.lookupType("count").Type(), requestTag{})
	if written := marshalNodeKey(body); len(requests.errs) != 0 || !strings.Contains(written, "integer") || !strings.Contains(written, "string") {
		t.Errorf("request shape = %s, %v", written, requests.errs)
	}
}
