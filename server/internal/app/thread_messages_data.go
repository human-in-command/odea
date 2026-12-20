package app

import (
	"context"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// GetThreadTeamID returns the team_id of threadID, if any.
func (s *MessagingService) GetThreadTeamID(ctx context.Context, threadID int64) (*int64, error) {
	return s.repo.GetThreadTeamID(ctx, threadID)
}

// ListThreadInvolvedAgentIDs returns agent IDs from participants, pending invites, and reactions in threadID.
func (s *MessagingService) ListThreadInvolvedAgentIDs(ctx context.Context, threadID int64) ([]int64, error) {
	return s.repo.ListThreadInvolvedAgentIDs(ctx, threadID)
}

// GetTeamThreadTeamName returns the team name when threadID is team-scoped.
func (s *MessagingService) GetTeamThreadTeamName(ctx context.Context, threadID int64) (string, error) {
	return s.repo.GetTeamThreadTeamName(ctx, threadID)
}

// ListMessageAttachmentsRaw returns primary attachments for msgIDs.
func (s *MessagingService) ListMessageAttachmentsRaw(ctx context.Context, msgIDs []int64) ([]ports.MessageAttachmentRaw, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListMessageAttachmentsRaw(ctx, msgIDs)
}

// ListMessageFilesRaw returns ordered message files for msgIDs.
func (s *MessagingService) ListMessageFilesRaw(ctx context.Context, msgIDs []int64) ([]ports.MessageFileRaw, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListMessageFilesRaw(ctx, msgIDs)
}

// ListMessageExtrasRaw returns extra metadata columns for msgIDs.
func (s *MessagingService) ListMessageExtrasRaw(ctx context.Context, msgIDs []int64) ([]ports.MessageExtraRaw, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListMessageExtrasRaw(ctx, msgIDs)
}

// ListThreadSecretMeta returns entrusted secret metadata for threadID.
func (s *MessagingService) ListThreadSecretMeta(ctx context.Context, threadID int64) ([]ports.MessageSecretMetaRaw, error) {
	return s.repo.ListThreadSecretMeta(ctx, threadID)
}

// ListThreadReactionsRaw returns all reactions in threadID ordered chronologically.
func (s *MessagingService) ListThreadReactionsRaw(ctx context.Context, threadID int64) ([]domain.Reaction, error) {
	return s.repo.ListThreadReactionsRaw(ctx, threadID)
}
