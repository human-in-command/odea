package app

import (
	"context"

	"odea/server/internal/ports"
)

// ListPendingAgentInvites returns pending agent invites awaiting owner decision for threadID.
func (s *MessagingService) ListPendingAgentInvites(ctx context.Context, threadID int64) ([]ports.RawAgentInvite, error) {
	return s.repo.ListPendingAgentInvites(ctx, threadID)
}

// ListPendingInvitations returns pending offline invitations for threadID.
func (s *MessagingService) ListPendingInvitations(ctx context.Context, threadID int64) ([]ports.RawInvitation, error) {
	return s.repo.ListPendingInvitations(ctx, threadID)
}

// ListRecentHumanMessages returns up to 20 recent non-deleted human-authored messages in threadID.
func (s *MessagingService) ListRecentHumanMessages(ctx context.Context, threadID, userID int64) ([]ports.HumanMessageRef, error) {
	return s.repo.ListRecentHumanMessages(ctx, threadID, userID)
}

// ListThreadReceipts returns read receipts for non-human sessions in threadID excluding authorID.
func (s *MessagingService) ListThreadReceipts(ctx context.Context, threadID, authorID int64) ([]ports.ReceiptRow, error) {
	return s.repo.ListThreadReceipts(ctx, threadID, authorID)
}

// ListRecipientBoxes returns open non-human recipient session cursors in threadID excluding authorID.
func (s *MessagingService) ListRecipientBoxes(ctx context.Context, threadID, authorID int64) ([]ports.RecipientBoxRow, error) {
	return s.repo.ListRecipientBoxes(ctx, threadID, authorID)
}
