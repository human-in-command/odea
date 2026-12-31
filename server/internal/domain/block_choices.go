package domain

import (
	"encoding/json"
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

// A nil stored list means the block predates per-block choices: the deck's nature and choices then apply, except to a short heading.
func BlockChoices(blockType string, content *string, stored []byte, deckNature string, deckChoices []DeckChoice) []DeckChoice {
	if blockType == "section" {
		return nil
	}
	if stored != nil {
		return ParseDeckChoices(stored)
	}
	if deckNature != "decide" || IsBlockHeader(blockType, content) {
		return nil
	}
	if len(deckChoices) == 0 {
		return DefaultDeckChoices()
	}
	return deckChoices
}

func ParseDeckChoices(stored []byte) []DeckChoice {
	if len(stored) == 0 {
		return nil
	}
	var out []DeckChoice
	if err := json.Unmarshal(stored, &out); err != nil || len(out) == 0 {
		return nil
	}
	return out
}

// Never NULL, so that the deck's nature never applies to a block that stated its choices.
func EncodeBlockChoices(choices []DeckChoice) ([]byte, error) {
	if len(choices) == 0 {
		return []byte("[]"), nil
	}
	return json.Marshal(choices)
}

func UndecidedBlockStatus(choices []DeckChoice) *string {
	if len(choices) == 0 {
		return nil
	}
	st := "to_review"
	return &st
}

func ChoiceResumes(status string, choices []DeckChoice) bool {
	key := NormalizeDeckChoiceKey(status)
	if key == "to_redo" {
		return true
	}
	for _, c := range choices {
		if c.Resume && NormalizeDeckChoiceKey(c.Key) == key {
			return true
		}
	}
	return false
}

func BlockAsksDecision(b Block) bool {
	return b.ArchivedAt == nil && len(b.Choices) > 0
}

func BlockCommentedByHuman(b Block) bool {
	for _, rm := range b.Remarks {
		if IsHumanAgentType(rm.Author.AgentType) {
			return true
		}
	}
	return false
}

func BlockAwaitsDecision(b Block) bool {
	return BlockAsksDecision(b) && !IsBlockDecided(b.Status) && !BlockCommentedByHuman(b)
}

func DeckChoicesOf(blocks []Block) []DeckChoice {
	var out []DeckChoice
	seen := map[string]bool{}
	for _, b := range blocks {
		if !BlockAsksDecision(b) {
			continue
		}
		for _, c := range b.Choices {
			if !seen[c.Key] {
				seen[c.Key] = true
				out = append(out, c)
			}
		}
	}
	return out
}

func ValidateBlockChoices(blockType string, raw []DeckChoice) ([]DeckChoice, *Refusal) {
	if blockType == "section" && len(raw) > 0 {
		return nil, InvalidInput(
			apiv3.CodeInvalidChoices,
			"A section asks no decision.",
			"Put the choices on a panel below the section.",
			apiv3.FieldProblem{Name: "choices", Problem: "not supported on sections"},
		)
	}
	return ValidateDeckChoices(raw)
}

func CheckChoicesAudience(choices []DeckChoice, audience string) *Refusal {
	if len(choices) == 0 || audience != "agents" {
		return nil
	}
	return InvalidInput(
		apiv3.CodeInvalidChoices,
		"Only the human takes decisions, and this deck is for agents.",
		"Drop the choices, or put the panel in a deck for the human.",
		apiv3.FieldProblem{Name: "choices", Problem: "not supported on a deck for agents"},
	)
}

// Open human remarks come first, so that truncation never drops them.
func DeckDoneTally(d Deck) *string {
	open := 0
	count := func(remarks []BlockRemark) {
		for _, rm := range remarks {
			if rm.ResolvedAt == nil && IsHumanAgentType(rm.Author.AgentType) {
				open++
			}
		}
	}
	count(d.GlobalRemarks)
	for _, b := range d.Blocks {
		count(b.Remarks)
	}
	var parts []string
	switch {
	case open == 1:
		parts = append(parts, "1 remark")
	case open > 1:
		parts = append(parts, fmt.Sprintf("%d remarks", open))
	}
	if d.Nature != "read" {
		parts = append(parts, DecisionTally(d.Blocks))
	}
	if len(parts) == 0 {
		return nil
	}
	tally := strings.Join(parts, ", ")
	return &tally
}

func DeckFeedbackCommentOf(d Deck) DeckFeedbackComment {
	for _, b := range d.Blocks {
		if b.ArchivedAt == nil && BlockAsksDecision(b) && IsBlockDecided(b.Status) {
			return DeckFeedbackCommentDecided
		}
	}
	return DeckFeedbackCommentRead
}
