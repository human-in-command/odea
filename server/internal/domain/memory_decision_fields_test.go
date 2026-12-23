package domain

import (
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestDecisionFieldsOptionOnly(t *testing.T) {
	t.Parallel()
	c := memoryTestCard()
	c.AnswerOptions = []int{1}
	d, ok := MemoryDecisionFromCard(c)
	if !ok || d.Choice != "Add a column" || d.Words != "" || d.Automatic {
		t.Fatalf("decision = %+v, %v", d, ok)
	}
	f := MemoryMatchFromDecision(d).DecisionFields
	if f.Question != "Which storage?" || f.Answer != "Add a column" || f.AnswerText != "" || f.Automatic {
		t.Errorf("fields = %+v", f)
	}
}

func TestDecisionFieldsWordsOnly(t *testing.T) {
	t.Parallel()
	c := memoryTestCard()
	c.AnswerText = "  Neither: wait for the other lot.  "
	d, ok := MemoryDecisionFromCard(c)
	if !ok || d.Choice != "" || d.Words != "Neither: wait for the other lot." {
		t.Fatalf("decision = %+v, %v", d, ok)
	}
	f := MemoryMatchFromDecision(d).DecisionFields
	if f.Answer != "" || f.AnswerText != "Neither: wait for the other lot." {
		t.Errorf("fields = %+v: a word-only card has no answer, its words are answer_text", f)
	}
}

func TestDecisionFieldsSeveralOptionsAndWords(t *testing.T) {
	t.Parallel()
	c := memoryTestCard()
	c.Options = []string{"Keep the table", "Add a column", "Drop it — then — ask"}
	c.AnswerOptions = []int{0, 2, 9}
	c.AnswerText = "Only after the audit."
	d, ok := MemoryDecisionFromCard(c)
	if !ok {
		t.Fatal("not a decision")
	}
	f := MemoryMatchFromDecision(d).DecisionFields
	if f.Answer != "Keep the table\nDrop it — then — ask" {
		t.Errorf("answer = %q: one option per line, out-of-range indexes ignored", f.Answer)
	}
	if f.AnswerText != "Only after the audit." {
		t.Errorf("answer_text = %q", f.AnswerText)
	}
	// The excerpt keeps the old formula: options joined with the separator, then the words.
	if want := "Keep the table — Drop it — then — ask — Only after the audit."; d.Answer != want {
		t.Errorf("decision answer = %q, want %q", d.Answer, want)
	}
}

func TestDecisionFieldsAutomaticAnswerHasNoWording(t *testing.T) {
	t.Parallel()
	c := memoryTestCard()
	c.AnsweredByHuman = false
	c.AnswerOptions = []int{0}
	c.AutoAnswer = apiv3.AutoAnswerStatusSent
	d, ok := MemoryDecisionFromCard(c)
	if !ok || d.SaidByHuman || !d.Automatic {
		t.Fatalf("decision = %+v, %v", d, ok)
	}
	if d.Answer != AutomaticAnswerText("Keep the table") {
		t.Errorf("excerpt answer = %q: the automatic wording stays in the excerpt formula", d.Answer)
	}
	f := MemoryMatchFromDecision(d).DecisionFields
	if f.Answer != "Keep the table" || f.AnswerText != "" || !f.Automatic {
		t.Errorf("fields = %+v: answer is the option alone, automatic is true", f)
	}
}

func TestDecisionFieldsRegisterEntry(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	d, ok := MemoryDecisionFromRegister(MemoryRegisterEntry{ID: 3, ThreadID: 7, Kind: DecisionKindDecision, Text: "Ship it", SaidByHuman: true, At: at})
	if !ok {
		t.Fatal("not a decision")
	}
	f := MemoryMatchFromDecision(d).DecisionFields
	if f.Question != "" || f.Answer != "Ship it" || f.AnswerText != "" || f.Automatic {
		t.Errorf("fields = %+v: a register entry has its text as answer only", f)
	}
}

func TestDecisionFieldsLongQuestionKeepsWholeAnswer(t *testing.T) {
	t.Parallel()
	c := memoryTestCard()
	c.Question = strings.Repeat("Which storage layer should the search index use? ", 6)
	c.AnswerOptions = []int{1}
	d, ok := MemoryDecisionFromCard(c)
	if !ok {
		t.Fatal("not a decision")
	}
	m := MemoryMatchFromDecision(d)
	if len([]rune(c.Question)) <= 200 {
		t.Fatal("fixture question must exceed 200 characters")
	}
	if m.DecisionFields.Answer != "Add a column" {
		t.Errorf("answer = %q: the answer must not be hidden by a long question", m.DecisionFields.Answer)
	}
	if got := m.DecisionFields.Question; got != c.Question {
		t.Errorf("question cut to %d runes, want it whole under the %d limit", len([]rune(got)), MemoryDecisionQuestionMaxRunes)
	}
	if want := memoryExcerpt(c.Question+" → Add a column", nil, MemoryExcerptMaxRunes); m.Excerpt(nil) != want {
		t.Errorf("excerpt = %q, want the unchanged formula %q", m.Excerpt(nil), want)
	}
	if n := len([]rune(m.Excerpt(nil))); n > MemoryExcerptMaxRunes {
		t.Errorf("excerpt has %d runes", n)
	}
}

func TestDecisionFieldsCutAtTheirLimits(t *testing.T) {
	t.Parallel()
	c := memoryTestCard()
	c.Question = strings.Repeat("q", MemoryDecisionQuestionMaxRunes+50)
	c.AnswerText = strings.Repeat("w", MemoryDecisionAnswerTextMaxRunes+50)
	c.Options = []string{strings.Repeat("o", MemoryDecisionAnswerMaxRunes+50)}
	c.AnswerOptions = []int{0}
	d, ok := MemoryDecisionFromCard(c)
	if !ok {
		t.Fatal("not a decision")
	}
	f := MemoryMatchFromDecision(d).DecisionFields
	for name, got := range map[string]struct {
		text string
		max  int
	}{
		"question":    {f.Question, MemoryDecisionQuestionMaxRunes},
		"answer":      {f.Answer, MemoryDecisionAnswerMaxRunes},
		"answer_text": {f.AnswerText, MemoryDecisionAnswerTextMaxRunes},
	} {
		if n := len([]rune(got.text)); n != got.max || !strings.HasSuffix(got.text, "…") {
			t.Errorf("%s: %d runes, want %d runes ending with an ellipsis", name, n, got.max)
		}
	}
}

func TestDecisionFieldsEmptyOutsideDecisions(t *testing.T) {
	t.Parallel()
	m := MemoryMatch{Kind: MemoryResultKindMessage, ID: 5, Text: "le bilan"}
	if m.DecisionFields != (MemoryDecisionFields{}) {
		t.Errorf("a message carries decision fields: %+v", m.DecisionFields)
	}
}
