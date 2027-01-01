package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

type MemoryDecisionSource = apiv3.MemoryDecisionSource

const (
	MemoryDecisionSourceCard     = apiv3.MemoryDecisionSourceCard
	MemoryDecisionSourceRegister = apiv3.MemoryDecisionSourceRegister
)

type MemoryDecision struct {
	Source      MemoryDecisionSource
	ID          int64
	ThreadID    int64
	At          time.Time
	Question    string
	Answer      string
	SaidByHuman bool
	Choice      string
	Words       string
	Automatic   bool
}

type MemoryCard struct {
	MessageID       int64
	ThreadID        int64
	Question        string
	Options         []string
	AnswerOptions   []int
	AnswerText      string
	AnsweredAt      *time.Time
	AnsweredByHuman bool
	WithdrawnAt     *time.Time
	DeletedAt       *time.Time
	AutoAnswer      apiv3.AutoAnswerStatus
}

type MemoryRegisterEntry struct {
	ID          int64
	ThreadID    int64
	Kind        DecisionKind
	Text        string
	SaidByHuman bool
	At          time.Time
}

// Kept identical to the separator of a card's answer message.
const memoryAnswerSeparator = " — "

func chosenTexts(options []string, chosen []int) []string {
	parts := make([]string, 0, len(chosen))
	for _, idx := range chosen {
		if idx >= 0 && idx < len(options) {
			parts = append(parts, options[idx])
		}
	}
	return parts
}

func joinedAnswer(options []string, chosen []int, text string) string {
	parts := chosenTexts(options, chosen)
	if t := strings.TrimSpace(text); t != "" {
		parts = append(parts, t)
	}
	return strings.Join(parts, memoryAnswerSeparator)
}

// Closing or withdrawing a card decides nothing.
// A corrected automatic answer is no longer a decision.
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
