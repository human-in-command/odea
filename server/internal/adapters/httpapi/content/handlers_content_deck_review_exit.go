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

// BuildDeckReviewExitMessage builds the thread system message for a human
// finishing a deck review (validate, archive done=true, or filing with open
// remarks). Open remarks are never auto-resolved so the author can still read
// and resolve them after seeing the summary.
func BuildDeckReviewExitMessage(threadID int64, deck domain.Deck, whoName string, remarks []domain.BlockRemark) (string, domain.DocumentEvent, bool) {
	if len(remarks) == 0 && domain.DeckNature(deck.Nature) != domain.DeckNatureDecide {
		return "", domain.DocumentEvent{}, false
	}
	eventData := domain.DocumentEvent{
		Actor:         domain.HumanEventActor(whoName),
		ArchiveAction: domain.DocumentArchiveActionArchive,
		Deck:          true,
		DocumentID:    deck.ID,
		Done:          true,
		Filed:         true,
		// the round "I'm done" closes: the round history dates it there (#136, #1915)
		Round:    closedRound(deck),
		ThreadID: threadID,
		Title:    deck.Title,
	}
	if len(remarks) == 0 {
		return fmt.Sprintf("%s finished with %q", whoName, deck.Title), eventData, true
	}
	shortSummary, detail := BuildFeedbackSummaries(deck, deck.Blocks, remarks)
	eventData.Feedback = true
	if shortSummary != "" {
		eventData.Summary = shortSummary
	}
	if detail != "" {
		eventData.Detail = detail
	}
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
