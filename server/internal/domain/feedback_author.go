package domain

import "slices"

type FeedbackAuthor struct {
	AgentID   int64
	SessionID *int64
	Chain     []SessionChainLink
	Lines     map[int64][]*int64
}

func (author FeedbackAuthor) Reach() (FeedbackRecipient, bool) {
	asWritten := FeedbackRecipient{AgentID: author.AgentID}
	if author.SessionID == nil {
		return asWritten, len(author.Lines[author.AgentID]) > 0
	}
	asWritten.SessionID = *author.SessionID
	for _, link := range slices.Backward(author.Chain) {
		if !link.Alive && !link.Hibernated {
			continue
		}
		takesPart := slices.ContainsFunc(author.Lines[link.AgentID], func(line *int64) bool {
			return line == nil || *line == link.SessionID
		})
		return FeedbackRecipient{AgentID: link.AgentID, SessionID: link.SessionID}, takesPart
	}
	return asWritten, false
}
