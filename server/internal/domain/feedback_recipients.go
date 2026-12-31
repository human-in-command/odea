package domain

import (
	"encoding/json"
	"slices"
)

type FeedbackRecipient struct {
	AgentID   int64 `json:"agent_id"`
	SessionID int64 `json:"session_id,omitempty"`
}

func FeedbackRecipients(owner FeedbackAuthor, panels map[int64]FeedbackAuthor, touched []int64) []FeedbackRecipient {
	authors := map[FeedbackRecipient]bool{}
	reached := func(author FeedbackAuthor) (FeedbackRecipient, bool) {
		if author.AgentID <= 0 {
			return FeedbackRecipient{}, false
		}
		recipient, takesPart := author.Reach()
		authors[recipient] = true
		return recipient, takesPart
	}
	var out []FeedbackRecipient
	add := func(author FeedbackAuthor) {
		if recipient, ok := reached(author); ok && !slices.Contains(out, recipient) {
			out = append(out, recipient)
		}
	}
	add(owner)
	for _, panelID := range touched {
		add(panels[panelID])
	}
	for _, author := range panels {
		reached(author)
	}
	if len(authors) <= 1 {
		return nil
	}
	return out
}

func FeedbackTouchedPanels(deck Deck, remarks []BlockRemark, sends []DeckSend, humanAgentIDs []int64) []int64 {
	var out []int64
	add := func(id int64) {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	upTo := ReaderRound(deck.State, deck.Round, nil)
	for _, block := range deck.Blocks {
		if block.ArchivedAt == nil && block.Status != nil && DeckAnswerUnsent(upTo, block.UpdatedAt, sends) &&
			slices.Contains(humanAgentIDs, block.UpdatedBy) {
			add(block.ID)
		}
	}
	for _, remark := range remarks {
		if remark.BlockID != nil {
			add(*remark.BlockID)
		}
	}
	for _, correction := range deck.Corrections {
		add(correction.BlockID)
	}
	if deck.Earlier != nil {
		for _, choice := range deck.Earlier.Choices {
			add(choice.Panel.ID)
		}
	}
	return out
}

func FeedbackReaches(recipients []FeedbackRecipient, agentID int64, sessionLine []int64) bool {
	if len(recipients) == 0 {
		return true
	}
	return slices.ContainsFunc(recipients, func(recipient FeedbackRecipient) bool {
		if recipient.SessionID == 0 {
			return recipient.AgentID == agentID
		}
		return slices.Contains(sessionLine, recipient.SessionID)
	})
}

func FeedbackRecipientsOf(event string, eventData []byte) []FeedbackRecipient {
	if (event != string(EventKindDocument) && event != string(EventKindQuestionExpired)) || len(eventData) == 0 {
		return nil
	}
	var data struct {
		Recipients []FeedbackRecipient `json:"recipients"`
	}
	if json.Unmarshal(eventData, &data) != nil {
		return nil
	}
	return data.Recipients
}
