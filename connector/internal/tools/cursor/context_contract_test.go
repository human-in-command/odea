package cursor

import (
	"testing"

	"odea/connector/internal/contract"
)

func TestReadContextIsACumulative(t *testing.T) {
	a := &Agent{Convs: map[string]*conversation{
		"c": {Key: "c", Tokens: &cursorTokens{Context: 2253319, ContextAt: "2026-10-26T22:17:00Z"}},
	}}
	cx, err := a.ReadContext(&contract.LocalSession{Key: "c"})
	if err != nil || cx == nil {
		t.Fatalf("mesure attendue : err %v, %+v", err, cx)
	}
	if cx.Nature != contract.NatureCumulative {
		t.Errorf("nature : %q, veut cumul", cx.Nature)
	}
	if cx.Used != 2253319 || cx.Max != 0 {
		t.Errorf("valeur : %+v", cx)
	}
}
