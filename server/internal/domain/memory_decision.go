package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// MemoryDecisionSource aliases apiv3.MemoryDecisionSource.
type MemoryDecisionSource = apiv3.MemoryDecisionSource

// Memory decision sources.
const (
	MemoryDecisionSourceCard     = apiv3.MemoryDecisionSourceCard
	MemoryDecisionSourceRegister = apiv3.MemoryDecisionSourceRegister
)

// MemoryDecision is a decision as memory reads it, where it was taken: an
// answered card or a decision entry of a thread's register. Nothing is copied.
type MemoryDecision struct {
	Source      MemoryDecisionSource
	ID          int64 // the card's message, or the register entry
	ThreadID    int64
	At          time.Time
	Question    string // empty for a register entry
	Answer      string
	SaidByHuman bool
	// Choice is the answer alone, without the written words: the chosen
	// options, one per line, or the text of a register entry.
	Choice string
	// Words is the text the person wrote with the answer, trimmed; empty when
	// there is none.
	Words string
	// Automatic is true when Odea sent the answer, not the person.
	Automatic bool
}

// MemoryCard holds the fields of a card that decide whether it is a decision.
type MemoryCard struct {
	MessageID       int64
	ThreadID        int64
	Question        string
	Options         []string
	AnswerOptions   []int // 0-based indexes into Options
	AnswerText      string
	AnsweredAt      *time.Time
	AnsweredByHuman bool
	WithdrawnAt     *time.Time
	DeletedAt       *time.Time
	// AutoAnswer is the status of the card's automatic answer, empty without
	// one.
	AutoAnswer apiv3.AutoAnswerStatus
}

// MemoryRegisterEntry holds the fields of a register entry.
type MemoryRegisterEntry struct {
	ID          int64
	ThreadID    int64
	Kind        DecisionKind
	Text        string
	SaidByHuman bool
	At          time.Time
}

// memoryAnswerSeparator joins the chosen options and the written answer, as
// the answer message of a card does.
const memoryAnswerSeparator = " — "

// chosenTexts returns the texts of the chosen options, in order. Indexes
// outside the options are ignored.
func chosenTexts(options []string, chosen []int) []string {
	parts := make([]string, 0, len(chosen))
	for _, idx := range chosen {
		if idx >= 0 && idx < len(options) {
			parts = append(parts, options[idx])
		}
	}
	return parts
}

// joinedAnswer is the answer as one line: the chosen options, in order, then
// the text. Indexes outside the options are ignored.
func joinedAnswer(options []string, chosen []int, text string) string {
	parts := chosenTexts(options, chosen)
	if t := strings.TrimSpace(text); t != "" {
		parts = append(parts, t)
	}
	return strings.Join(parts, memoryAnswerSeparator)
}

// MemoryDecisionFromCard reads an answered card as a decision. A card is a
// decision only when it was answered and is neither withdrawn nor deleted:
// closing or withdrawing a card decides nothing. The answer is the chosen
// options, then the whole written text. An automatic answer is not said by the
// person and says so; a corrected one is no longer a decision.
func MemoryDecisionFromCard(c MemoryCard) (MemoryDecision, bool) {
	if c.AnsweredAt == nil || c.WithdrawnAt != nil || c.DeletedAt != nil || c.AutoAnswer == apiv3.AutoAnswerStatusCorrected {
		return MemoryDecision{}, false
	}
	answer, saidByHuman := joinedAnswer(c.Options, c.AnswerOptions, c.AnswerText), c.AnsweredByHuman
	automatic := c.AutoAnswer == apiv3.AutoAnswerStatusSent
	if automatic {
		answer, saidByHuman = AutomaticAnswerText(answer), false
	}
	return MemoryDecision{
		Source:      MemoryDecisionSourceCard,
		ID:          c.MessageID,
		ThreadID:    c.ThreadID,
		At:          *c.AnsweredAt,
		Question:    c.Question,
		Answer:      answer,
		SaidByHuman: saidByHuman,
		Choice:      strings.Join(chosenTexts(c.Options, c.AnswerOptions), "\n"),
		Words:       strings.TrimSpace(c.AnswerText),
		Automatic:   automatic,
	}, true
}

// MemoryDecisionFromRegister reads a register entry as a decision: only the
// entries of kind decision are; closings, renames and mandates are not.
func MemoryDecisionFromRegister(e MemoryRegisterEntry) (MemoryDecision, bool) {
	if e.Kind != DecisionKindDecision {
		return MemoryDecision{}, false
	}
	return MemoryDecision{
		Source:      MemoryDecisionSourceRegister,
		ID:          e.ID,
		ThreadID:    e.ThreadID,
		At:          e.At,
		Answer:      e.Text,
		SaidByHuman: e.SaidByHuman,
		Choice:      e.Text,
	}, true
}

// SortMemoryDecisions orders decisions most recent first; equal times fall
// back to source, then id, descending, so the order never depends on input.
func SortMemoryDecisions(ds []MemoryDecision) {
	slices.SortStableFunc(ds, func(a, b MemoryDecision) int {
		if c := b.At.Compare(a.At); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Source, a.Source); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
}
