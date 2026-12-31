package webcontract

import (
	"go/types"
	"slices"
	"strings"
	"testing"
)

// namedBody is a decoded struct type with the name and the field given, as a
// handler declares it.
func namedBody(name, field string) types.Type {
	obj := types.NewTypeName(0, nil, name, nil)
	pkg := types.NewPackage("odea/server/internal/adapters/httpapi", "httpapi")
	st := types.NewStruct([]*types.Var{types.NewField(0, pkg, strings.ToUpper(field[:1])+field[1:], types.Typ[types.String], false)}, []string{`json:"` + field + `"`})
	return types.NewNamed(obj, st, nil)
}

func TestSilenceBodyLeavesOutWhatIsNotSent(t *testing.T) {
	body := bodyRead{form: true, raw: true, types: []types.Type{namedBody("uploadJSON", "name")}}
	got, gaps, err := silenceBody(body, "multipart,json")
	if err != nil {
		t.Fatal(err)
	}
	if got.form || len(got.types) != 0 || !got.raw {
		t.Errorf("silenced body keeps form=%v types=%d raw=%v, want the raw body only", got.form, len(got.types), got.raw)
	}
	if want := []string{"(multipart)", "name"}; !slices.Equal(gaps, want) {
		t.Errorf("gaps = %v, want %v: a silenced form must stay listed", gaps, want)
	}
}

func TestSilenceBodyKeepsOneNamedType(t *testing.T) {
	body := bodyRead{types: []types.Type{namedBody("incidentPayload", "kind"), types.NewSlice(namedBody("incidentPayload", "kind"))}}
	got, gaps, err := silenceBody(body, "keep=incidentPayload")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.types) != 1 || got.types[0].(*types.Named).Obj().Name() != "incidentPayload" {
		t.Errorf("kept %v, want only incidentPayload", got.types)
	}
	if want := []string{"*"}; !slices.Equal(gaps, want) {
		t.Errorf("gaps = %v, want %v", gaps, want)
	}
}

func TestSilenceBodyRefusesWhatTheHandlerDoesNotRead(t *testing.T) {
	for _, words := range []string{"text", "keep=missing", "json", "unknown"} {
		if _, _, err := silenceBody(bodyRead{raw: true}, words); err == nil {
			t.Errorf("silent %q accepted on a body that does not read it", words)
		}
	}
}
