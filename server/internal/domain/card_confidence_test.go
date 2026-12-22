package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func confStr(s string) *string { return &s }

func confInt(n int) *int { return &n }

func refusalOf(t *testing.T, err error) *Refusal {
	t.Helper()
	var r *Refusal
	if !errors.As(err, &r) {
		t.Fatalf("error %v is not a refusal", err)
	}
	return r
}

func TestCheckCardConfidenceWithoutFlagsKeepsNothing(t *testing.T) {
	card, err := CheckCardConfidence(nil, nil, 2, confInt(0))
	if err != nil {
		t.Fatalf("a card without flags refused: %v", err)
	}
	if card.Confidences != nil || card.Stakes != "" || card.ProjectFromSession {
		t.Fatalf("a card without flags keeps %+v, want nothing", card)
	}
}

func TestCheckCardConfidenceKeepsValidCard(t *testing.T) {
	card, err := CheckCardConfidence(confStr("96|3"), confStr("none"), 2, confInt(0))
	if err != nil {
		t.Fatalf("valid card refused: %v", err)
	}
	if !reflect.DeepEqual(card.Confidences, []int{96, 3}) {
		t.Errorf("confidences = %v, want [96 3]", card.Confidences)
	}
	if card.Stakes != apiv3.CardStakesNone {
		t.Errorf("stakes = %q, want none", card.Stakes)
	}
	if !card.ProjectFromSession {
		t.Error("a card with a confidence must record the session project")
	}
}

func TestCheckCardConfidenceSingleOptionAndNoRecommendation(t *testing.T) {
	card, err := CheckCardConfidence(confStr("96"), confStr("other"), 1, nil)
	if err != nil {
		t.Fatalf("one option with no recommendation refused: %v", err)
	}
	if !reflect.DeepEqual(card.Confidences, []int{96}) || card.Stakes != apiv3.CardStakesOther {
		t.Errorf("card = %+v", card)
	}
}

func TestCheckCardConfidenceRefusals(t *testing.T) {
	cases := []struct {
		name       string
		confidence *string
		stakes     *string
		options    int
		recommend  *int
		status     int
		code       apiv3.RefusalCode
	}{
		{"stakes outside the list", confStr("96|3"), confStr("money"), 2, nil, 422, apiv3.CodeInvalidField},
		{"stakes without confidence", nil, confStr("none"), 2, nil, 422, apiv3.CodeInvalidField},
		{"confidence without stakes", confStr("96|3"), nil, 2, nil, 409, apiv3.CodeStakesRequired},
		{"letters in confidence", confStr("a|3"), confStr("none"), 2, nil, 422, apiv3.CodeInvalidField},
		{"empty part", confStr("96|"), confStr("none"), 2, nil, 422, apiv3.CodeInvalidField},
		{"sign in confidence", confStr("+9|1"), confStr("none"), 2, nil, 422, apiv3.CodeInvalidField},
		{"negative confidence", confStr("-1|3"), confStr("none"), 2, nil, 422, apiv3.CodeInvalidField},
		{"confidence above 100", confStr("101"), confStr("none"), 1, nil, 422, apiv3.CodeInvalidField},
		{"fewer numbers than options", confStr("96"), confStr("none"), 2, nil, 422, apiv3.CodeInvalidField},
		{"more numbers than options", confStr("96|3"), confStr("none"), 1, nil, 422, apiv3.CodeInvalidField},
		{"confidence without options", confStr("96"), confStr("none"), 0, nil, 422, apiv3.CodeInvalidField},
		{"recommend option 2", confStr("50|40"), confStr("none"), 2, confInt(1), 422, apiv3.CodeInvalidField},
		{"option 1 not strictly the highest", confStr("50|50"), confStr("none"), 2, nil, 422, apiv3.CodeInvalidField},
		{"total above 100", confStr("90|20"), confStr("none"), 2, nil, 422, apiv3.CodeInvalidField},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CheckCardConfidence(tc.confidence, tc.stakes, tc.options, tc.recommend)
			if err == nil {
				t.Fatal("expected a refusal, got none")
			}
			r := refusalOf(t, err)
			if r.Status != tc.status || r.Code != tc.code {
				t.Fatalf("refusal = %d %s, want %d %s (%s)", r.Status, r.Code, tc.status, tc.code, r.Why)
			}
			if r.Why == "" || r.WhatToDo == "" {
				t.Fatalf("refusal lacks why or what_to_do: %+v", r)
			}
		})
	}
}

func TestStakesRequiredListsTheValues(t *testing.T) {
	_, err := CheckCardConfidence(confStr("96|3"), nil, 2, nil)
	r := refusalOf(t, err)
	for _, v := range apiv3.AllCardStakes() {
		if !strings.Contains(r.WhatToDo, string(v)) {
			t.Errorf("what_to_do %q does not list %q", r.WhatToDo, v)
		}
	}
}
