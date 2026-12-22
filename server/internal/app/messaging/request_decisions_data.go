package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

// GetRequestDetailRow returns the stored request row and associated identities.
func (s *Service) GetRequestDetailRow(ctx context.Context, messageID int64) (messagingports.RequestDetailRow, error) {
	return s.stores.RequestDetail.GetRequestDetailRow(ctx, messageID)
}

// GetRequestParticipantReadsFrom returns the calling session's reads_from floor in threadID.
func (s *Service) GetRequestParticipantReadsFrom(ctx context.Context, threadID, agentID, sessionID int64) (int64, error) {
	return s.stores.RequestDetail.GetRequestParticipantReadsFrom(ctx, threadID, agentID, sessionID)
}

// ListRequestStatusRows returns recipient status rows for a request message.
func (s *Service) ListRequestStatusRows(ctx context.Context, messageID int64) ([]messagingports.RequestStatusRaw, error) {
	return s.stores.RequestDetail.ListRequestStatusRows(ctx, messageID)
}

// CountThreadDecisions returns the total number of decisions in threadID.
func (s *Service) CountThreadDecisions(ctx context.Context, threadID int64) (int, error) {
	return s.stores.ThreadDecisions.CountThreadDecisions(ctx, threadID)
}

// ListThreadDecisionRows returns up to limitPlusOne decision rows after afterID in threadID.
func (s *Service) ListThreadDecisionRows(ctx context.Context, threadID, afterID int64, limitPlusOne int) ([]messagingports.ThreadDecisionRaw, error) {
	return s.stores.ThreadDecisions.ListThreadDecisionRows(ctx, threadID, afterID, limitPlusOne)
}

// RecentThreadDecisionsCursor returns the id after which the latest register
// lines of threadID start.
func (s *Service) RecentThreadDecisionsCursor(ctx context.Context, threadID int64, recent int) (int64, error) {
	return s.stores.ThreadDecisions.RecentThreadDecisionsCursor(ctx, threadID, recent)
}
