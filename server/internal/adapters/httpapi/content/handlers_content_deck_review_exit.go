package content

import (
	"context"
	"fmt"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

// LoadOperatorHumanAgentIDs returns the human agent IDs belonging to userID.
func LoadOperatorHumanAgentIDs(ctx context.Context, svc *contentapp.Service, userID, primaryAgentID int64) []int64 {
	if svc == nil {
		if primaryAgentID > 0 {
			return []int64{primaryAgentID}
		}
		return []int64{}
	}
	return svc.LoadOperatorHumanAgentIDs(ctx, userID, primaryAgentID)
}

func (h *Handler) LoadOperatorHumanAgentIDs(ctx context.Context, userID, primaryAgentID int64) []int64 {
	return LoadOperatorHumanAgentIDs(ctx, h.deps.Content, userID, primaryAgentID)
}

// BuildDeckReviewExitMessage builds the thread system message of a deck filed with
// remarks the human never sent: they leave with the filing and are never resolved, so
// the author can still read and resolve them. Filing with nothing to say posts nothing.
func BuildDeckReviewExitMessage(threadID int64, deck domain.Deck, whoName string, remarks []domain.BlockRemark) (string, domain.DocumentEvent, bool) {
	if len(remarks) == 0 && len(deck.Corrections) == 0 && (deck.Earlier == nil || len(deck.Earlier.Choices) == 0) {
		return "", domain.DocumentEvent{}, false
	}
	shortSummary, detail := BuildFeedbackSummaries(deck, deck.Blocks, remarks, false)
	eventData := domain.DocumentEvent{
		Actor:         domain.HumanEventActor(whoName),
		ArchiveAction: domain.DocumentArchiveActionArchive,
		Deck:          true,
		Detail:        detail,
		DocumentID:    deck.ID,
		Done:          true,
		Feedback:      true,
		Filed:         true,
		// the round "I'm done" closes: the round history dates it there (#136, #1915)
		Round:    closedRound(deck),
		Summary:  shortSummary,
		Tally:    eventTally(deck),
		Remarks:  len(remarks),
		ThreadID: threadID,
		Title:    deck.Title,
	}
	eventData.EarlierOnly = !domain.FiledCarriesAnswer(deck, remarks, closedRound(deck))
	head := fmt.Sprintf("%s finished with %q", whoName, deck.Title)
	if shortSummary != "" {
		head += fmt.Sprintf(" (%s)", shortSummary)
	}
	head += fmt.Sprintf(" — odea deck read %d %d", threadID, deck.ID)
	content := head
	if detail != "" {
		content = head + "\n" + detail
	}
	return content, eventData, true
}
