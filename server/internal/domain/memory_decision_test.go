package domain

import (
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func memoryTestCard() MemoryCard {
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	return MemoryCard{
		MessageID:       42,
		ThreadID:        7,
		Question:        "Which storage?",
		Options:         []string{"Keep the table", "Add a column"},
		AnsweredAt:      &at,
		AnsweredByHuman: true,
	}
}

func TestMemoryDecisionFromCardAnsweredByOption(t *testing.T) {
	t.Parallel()
	c := memoryTestCard()
	c.AnswerOptions = []int{1}
	d, ok := MemoryDecisionFromCard(c)
	if !ok || d.Answer != "Add a column" || d.Source != MemoryDecisionSourceCard ||
		d.ID != 42 || d.ThreadID != 7 || d.Question != "Which storage?" || !d.SaidByHuman || !d.At.Equal(*c.AnsweredAt) {
		t.Fatalf("decision = %+v, %v", d, ok)
	}
}

func TestMemoryDecisionFromCardAnsweredByText(t *testing.T) {
	t.Parallel()
	c := memoryTestCard()
	c.AnswerText = "  Neither: wait for the other lot.  "
	d, ok := MemoryDecisionFromCard(c)
	if !ok || d.Answer != "Neither: wait for the other lot." {
		t.Fatalf("decision = %+v, %v", d, ok)
	}
}

func TestMemoryDecisionFromCardOptionThenWholeText(t *testing.T) {
	t.Parallel()
	c := memoryTestCard()
	c.AnswerOptions = []int{0}
	c.AnswerText = strings.Repeat("Long reasoning. ", 80)
	d, ok := MemoryDecisionFromCard(c)
	want := "Keep the table — " + strings.TrimSpace(c.AnswerText)
	if !ok || d.Answer != want {
		t.Fatalf("answer = %q (%d runes), want the option then the whole text", d.Answer, len([]rune(d.Answer)))
	}
	if len([]rune(d.Answer)) <= 500 {
		t.Fatal("fixture must exceed 500 runes")
	}
}

func TestMemoryDecisionFromCardIgnoresOptionsOutOfRange(t *testing.T) {
	t.Parallel()
	c := memoryTestCard()
	c.AnswerOptions = []int{-1, 5, 1}
	if d, ok := MemoryDecisionFromCard(c); !ok || d.Answer != "Add a column" {
		t.Fatalf("decision = %+v, %v", d, ok)
	}
}

func TestMemoryCardNotAnsweredIsNoDecision(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC)
	open := memoryTestCard()
	open.AnsweredAt = nil

	closedByHuman := memoryTestCard()
	closedByHuman.AnsweredAt = nil
	closedByHuman.WithdrawnAt = &at

	withdrawnByAgent := memoryTestCard()
	withdrawnByAgent.AnsweredAt = nil
	withdrawnByAgent.AnsweredByHuman = false
	withdrawnByAgent.WithdrawnAt = &at

	answeredThenWithdrawn := memoryTestCard()
	answeredThenWithdrawn.AnswerOptions = []int{0}
	answeredThenWithdrawn.WithdrawnAt = &at

	deleted := memoryTestCard()
	deleted.AnswerOptions = []int{0}
	deleted.DeletedAt = &at

	for name, c := range map[string]MemoryCard{
		"open": open, "closed by the human": closedByHuman, "withdrawn by an agent": withdrawnByAgent,
		"answered then withdrawn": answeredThenWithdrawn, "deleted": deleted,
	} {
		if d, ok := MemoryDecisionFromCard(c); ok {
			t.Errorf("%s: got decision %+v", name, d)
		}
	}
}

func TestMemoryDecisionFromRegisterKeepsOnlyDecisions(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	for _, kind := range apiv3.AllDecisionKinds() {
		e := MemoryRegisterEntry{ID: 3, ThreadID: 7, Kind: kind, Text: "Ship it", SaidByHuman: true, At: at}
		d, ok := MemoryDecisionFromRegister(e)
		if kind != DecisionKindDecision {
			if ok {
				t.Errorf("kind %q read as decision", kind)
			}
			continue
		}
		if !ok || d.Source != MemoryDecisionSourceRegister || d.Answer != "Ship it" || d.Question != "" || !d.SaidByHuman || d.ID != 3 {
			t.Errorf("decision = %+v, %v", d, ok)
		}
	}
}

func TestSortMemoryDecisionsMostRecentFirst(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	ds := []MemoryDecision{
		{Source: MemoryDecisionSourceCard, ID: 1, At: t0},
		{Source: MemoryDecisionSourceRegister, ID: 9, At: t0.Add(time.Hour)},
		{Source: MemoryDecisionSourceCard, ID: 5, At: t0.Add(time.Hour)},
		{Source: MemoryDecisionSourceCard, ID: 6, At: t0.Add(time.Hour)},
	}
	SortMemoryDecisions(ds)
	got := []int64{ds[0].ID, ds[1].ID, ds[2].ID, ds[3].ID}
	want := []int64{9, 6, 5, 1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}
