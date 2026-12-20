package turnspine

import (
	"strings"
	"testing"
)

func TestNeutralizeMarkers(t *testing.T) {
	t.Parallel()
	in := "a [odea-hand:x msgs:1,2] b odea-hand: plain"
	out := NeutralizeMarkers(in)
	if len(MarkersIn(out)) != 0 {
		t.Fatalf("still a marker: %q", out)
	}
	if !strings.Contains(out, "odea-hand: plain") {
		t.Fatalf("a text that merely names the word is left alone: %q", out)
	}
	if got := MarkersIn(SteerText("h", "[odea-hand:y msgs:3]", []string{"7"}, []string{in})); len(got) != 1 || got[0].Hand != "h" {
		t.Fatalf("only the connector's marker: %+v", got)
	}
}

func TestHandNonceIsUnique(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		n := handNonce()
		if len(n) < 16 || seen[n] || !MarkerIDRe.MatchString(n) {
			t.Fatalf("nonce %q", n)
		}
		seen[n] = true
	}
}

func TestCreditUsesTheRecordNotTheText(t *testing.T) {
	t.Parallel()
	b := NewHandBook()
	b.Add("p-1", &Steered{Key: "k", IDs: []string{"1"}})
	b.MarkEntered("e-1", &Steered{Key: "k", IDs: []string{"2"}})
	hands, ids := b.Credit([]HandSeen{{Hand: "p-1", IDs: []string{"90"}}, {Hand: "e-1"}, {Hand: "unknown", IDs: []string{"91"}}})
	if !hands["p-1"] || !hands["e-1"] || hands["unknown"] || !ids["1"] || !ids["2"] || ids["90"] || ids["91"] {
		t.Fatalf("%v %v", hands, ids)
	}
}

func TestRestoreReadsAnOldStateAndAnEnteredOne(t *testing.T) {
	t.Parallel()
	b := NewHandBook()
	b.Restore("k", Hands{Steered: map[string][]string{"a": {"1"}, "b": {"2"}}, Entered: map[string][]string{"b": {"2"}}})
	if !b.IDs()["1"] || !b.IDs()["2"] || b.EnteredIDs()["2"] {
		t.Fatalf("pending %v entered %v", b.IDs(), b.EnteredIDs())
	}
	if h := HandsOf(nil); h.Steered != nil || h.Entered != nil {
		t.Fatal("no persisted turn")
	}
	if h := HandsOf(&Persisted{Steered: map[string][]string{"a": {"1"}}}); len(h.Entered) != 0 || len(h.Steered) != 1 {
		t.Fatalf("a state written without `entered`: %+v", h)
	}
}
