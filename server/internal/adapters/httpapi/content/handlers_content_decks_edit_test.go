package content

import (
	"encoding/json"
	"errors"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func patchBody(t *testing.T, raw string) map[string]json.RawMessage {
	t.Helper()
	var body map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatalf("fixture %q: %v", raw, err)
	}
	return body
}

func TestDeckQuestionFromPatch(t *testing.T) {
	q, err := deckQuestionFromPatch(patchBody(t, `{"question":"Which one?"}`))
	if err != nil || q == nil || *q != "Which one?" {
		t.Fatalf("a string sets the question: %v %v", q, err)
	}
	q, err = deckQuestionFromPatch(patchBody(t, `{"question":null}`))
	if err != nil || q != nil {
		t.Fatalf("null removes the question: %v %v", q, err)
	}
	for name, raw := range map[string]string{
		"no field":    `{}`,
		"other field": `{"question":"Q","title":"T"}`,
		"only other":  `{"title":"T"}`,
		"not a text":  `{"question":3}`,
	} {
		_, err := deckQuestionFromPatch(patchBody(t, raw))
		var ref *domain.Refusal
		ok := errors.As(err, &ref)
		if !ok || ref.Code != apiv3.CodeInvalidField || ref.WhatToDo == "" {
			t.Errorf("%s: want an invalid_field refusal with what_to_do, got %v", name, err)
		}
	}
}

func TestRecommendedFromPatch(t *testing.T) {
	if rec, err := recommendedFromPatch(nil); rec != nil || err != nil {
		t.Errorf("absent: %v %v", rec, err)
	}
	if rec, err := recommendedFromPatch(json.RawMessage(`null`)); rec != nil || err != nil {
		t.Errorf("null: %v %v", rec, err)
	}
	if rec, err := recommendedFromPatch(json.RawMessage(`2`)); err != nil || rec == nil || *rec != 2 {
		t.Errorf("2: %v %v", rec, err)
	}
	if _, err := recommendedFromPatch(json.RawMessage(`"two"`)); err == nil {
		t.Error("a text must be refused")
	}
}

func TestDeckAndBlockWireCarryTheNewProperties(t *testing.T) {
	q := "Which one?"
	deck := DeckToJSON(domain.Deck{Question: &q, State: "ready"}, false)
	if deck.Question == nil || *deck.Question != q || deck.Turn != domain.DeckTurnNone {
		t.Errorf("deck wire: question %v turn %q", deck.Question, deck.Turn)
	}
	if DeckToJSON(domain.Deck{State: "ready"}, false).Question != nil {
		t.Error("a deck without question reads null")
	}
	rec := 2
	if got := BlockToJSON(domain.Block{Recommended: &rec}).Recommended; got == nil || *got != 2 {
		t.Errorf("block recommended = %v, want 2", got)
	}
	if BlockToJSON(domain.Block{}).Recommended != nil {
		t.Error("a block without recommendation reads null")
	}
}
