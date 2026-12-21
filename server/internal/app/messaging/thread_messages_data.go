package messaging

import (
	"context"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

// GetThreadTeamID returns the team_id of threadID, if any.
func (s *Service) GetThreadTeamID(ctx context.Context, threadID int64) (*int64, error) {
	return s.stores.ThreadMessagesContext.GetThreadTeamID(ctx, threadID)
}

// ListThreadInvolvedAgentIDs returns agent IDs from participants, pending invites, and reactions in threadID.
func (s *Service) ListThreadInvolvedAgentIDs(ctx context.Context, threadID int64) ([]int64, error) {
	return s.stores.ThreadMessagesContext.ListThreadInvolvedAgentIDs(ctx, threadID)
}

// GetTeamThreadTeamName returns the team name when threadID is team-scoped.
func (s *Service) GetTeamThreadTeamName(ctx context.Context, threadID int64) (string, error) {
	return s.stores.ThreadMessagesContext.GetTeamThreadTeamName(ctx, threadID)
}

// ListMessageAttachmentsRaw returns primary attachments for msgIDs.
func (s *Service) ListMessageAttachmentsRaw(ctx context.Context, msgIDs []int64) ([]messagingports.MessageAttachmentRaw, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	return s.stores.MessagePayloadData.ListMessageAttachmentsRaw(ctx, msgIDs)
}

// ListMessageFilesRaw returns ordered message files for msgIDs.
func (s *Service) ListMessageFilesRaw(ctx context.Context, msgIDs []int64) ([]messagingports.MessageFileRaw, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	return s.stores.MessagePayloadData.ListMessageFilesRaw(ctx, msgIDs)
}

// ListMessageExtrasRaw returns extra metadata columns for msgIDs.
func (s *Service) ListMessageExtrasRaw(ctx context.Context, msgIDs []int64) ([]messagingports.MessageExtraRaw, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	return s.stores.MessagePayloadData.ListMessageExtrasRaw(ctx, msgIDs)
}

// ListThreadSecretMeta returns entrusted secret metadata for threadID.
func (s *Service) ListThreadSecretMeta(ctx context.Context, threadID int64) ([]messagingports.MessageSecretMetaRaw, error) {
	return s.stores.ThreadMessagesContext.ListThreadSecretMeta(ctx, threadID)
}

// ListThreadReactionsRaw returns all reactions in threadID ordered chronologically.
func (s *Service) ListThreadReactionsRaw(ctx context.Context, threadID int64) ([]domain.Reaction, error) {
	return s.stores.ThreadMessagesContext.ListThreadReactionsRaw(ctx, threadID)
}
