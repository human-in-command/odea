package app

import (
	"context"

	"odea/server/internal/ports"
)

// GetRequestDetailRow returns the stored request row and associated identities.
func (s *MessagingService) GetRequestDetailRow(ctx context.Context, messageID int64) (ports.RequestDetailRow, error) {
	return s.repo.GetRequestDetailRow(ctx, messageID)
}

// GetRequestParticipantReadsFrom returns the calling session's reads_from floor in threadID.
func (s *MessagingService) GetRequestParticipantReadsFrom(ctx context.Context, threadID, agentID, sessionID int64) (int64, error) {
	return s.repo.GetRequestParticipantReadsFrom(ctx, threadID, agentID, sessionID)
}

// ListRequestStatusRows returns recipient status rows for a request message.
func (s *MessagingService) ListRequestStatusRows(ctx context.Context, messageID int64) ([]ports.RequestStatusRaw, error) {
	return s.repo.ListRequestStatusRows(ctx, messageID)
}

// CountThreadDecisions returns the total number of decisions in threadID.
func (s *MessagingService) CountThreadDecisions(ctx context.Context, threadID int64) (int, error) {
	return s.repo.CountThreadDecisions(ctx, threadID)
}

// ListThreadDecisionRows returns up to limitPlusOne decision rows after afterID in threadID.
func (s *MessagingService) ListThreadDecisionRows(ctx context.Context, threadID, afterID int64, limitPlusOne int) ([]ports.ThreadDecisionRaw, error) {
	return s.repo.ListThreadDecisionRows(ctx, threadID, afterID, limitPlusOne)
}
