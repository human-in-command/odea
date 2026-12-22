package domain

import (
	"strings"
	"testing"
)

func TestAutomaticFieldIsForTheSignedInHumanOnly(t *testing.T) {
	for _, kind := range []ActorKind{ActorAnonymous, ActorMachine, ActorSession, ActorOperator, ActorGateway} {
		got := AutomaticField(Actor{Kind: kind}, true)
		if want := kind == ActorOperator; (got != nil) != want || (got != nil && !*got) {
			t.Errorf("%v: got %v, want present=%v", kind, got, want)
		}
		if AutomaticField(Actor{Kind: kind}, false) != nil {
			t.Errorf("%v: a human answer must carry no field", kind)
		}
	}
}

func TestSuccessorCorrectedCardLines(t *testing.T) {
	if got := successorCorrectedCardLines([]HandoffThreadInventory{{ID: 4}}); got != nil {
		t.Fatalf("no corrected card: got %q", got)
	}
	got := strings.Join(successorCorrectedCardLines([]HandoffThreadInventory{
		{ID: 4, CorrectedCards: []HandoffCardSummary{{MessageID: 91}}},
	}), "\n")
	if !strings.Contains(got, "#91 (thread #4)") || strings.Contains(strings.ToLower(got), "automatic") {
		t.Fatalf("got %q", got)
	}
}
