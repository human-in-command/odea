package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

// ListPendingAgentInvites returns pending agent invites awaiting owner decision for threadID.
func (s *Service) ListPendingAgentInvites(ctx context.Context, threadID int64) ([]messagingports.RawAgentInvite, error) {
	return s.stores.ThreadInvites.ListPendingAgentInvites(ctx, threadID)
}

// ListPendingInvitations returns pending offline invitations for threadID.
func (s *Service) ListPendingInvitations(ctx context.Context, threadID int64) ([]messagingports.RawInvitation, error) {
	return s.stores.ThreadInvites.ListPendingInvitations(ctx, threadID)
}

// ListRecentHumanMessages returns up to 20 recent non-deleted human-authored messages in threadID.
func (s *Service) ListRecentHumanMessages(ctx context.Context, threadID, userID int64) ([]messagingports.HumanMessageRef, error) {
	return s.stores.ThreadInvites.ListRecentHumanMessages(ctx, threadID, userID)
}

// ListThreadReceipts returns read receipts for non-human sessions in threadID excluding authorID.
func (s *Service) ListThreadReceipts(ctx context.Context, threadID, authorID int64) ([]messagingports.ReceiptRow, error) {
	return s.stores.ThreadInvites.ListThreadReceipts(ctx, threadID, authorID)
}

// ListRecipientBoxes returns open non-human recipient session cursors in threadID excluding authorID.
func (s *Service) ListRecipientBoxes(ctx context.Context, threadID, authorID int64) ([]messagingports.RecipientBoxRow, error) {
	return s.stores.ThreadInvites.ListRecipientBoxes(ctx, threadID, authorID)
}
