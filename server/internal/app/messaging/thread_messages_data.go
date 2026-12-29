package messaging

import (
	"context"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

func (s *Service) GetThreadTeamID(ctx context.Context, threadID int64) (*int64, error) {
	return s.stores.ThreadMessagesContext.GetThreadTeamID(ctx, threadID)
}

func (s *Service) ListThreadInvolvedAgentIDs(ctx context.Context, threadID int64) ([]int64, error) {
	return s.stores.ThreadMessagesContext.ListThreadInvolvedAgentIDs(ctx, threadID)
}

func (s *Service) GetTeamThreadTeamName(ctx context.Context, threadID int64) (string, error) {
	return s.stores.ThreadMessagesContext.GetTeamThreadTeamName(ctx, threadID)
}

func (s *Service) ListMessageAttachmentsRaw(ctx context.Context, msgIDs []int64) ([]messagingports.MessageAttachmentRaw, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	rows, err := s.stores.MessagePayloadData.ListMessageAttachmentsRaw(ctx, msgIDs)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].ContentKeyID != nil && rows[i].ThreadID > 0 {
			name, derr := domain.DecryptAttachmentName(s.secretKeys, rows[i].ThreadID, rows[i].ContentKeyID, rows[i].AttName)
			if derr != nil {
				return nil, derr
			}
			rows[i].AttName = name
		}
	}
	return rows, nil
}

func (s *Service) ListMessageFilesRaw(ctx context.Context, msgIDs []int64) ([]messagingports.MessageFileRaw, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	rows, err := s.stores.MessagePayloadData.ListMessageFilesRaw(ctx, msgIDs)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].ContentKeyID != nil && rows[i].ThreadID > 0 {
			name, derr := domain.DecryptAttachmentName(s.secretKeys, rows[i].ThreadID, rows[i].ContentKeyID, rows[i].AttName)
			if derr != nil {
				return nil, derr
			}
			rows[i].AttName = name
		}
	}
	return rows, nil
}

func (s *Service) ListMessageExtrasRaw(ctx context.Context, msgIDs []int64) ([]messagingports.MessageExtraRaw, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	return s.stores.MessagePayloadData.ListMessageExtrasRaw(ctx, msgIDs)
}

func (s *Service) ListQuestionAnswerStates(ctx context.Context, msgIDs []int64, isOperator bool) (map[int64]*apiv3.QuestionAnswerState, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	return s.stores.MessagePayloadData.ListQuestionAnswerStates(ctx, msgIDs, isOperator)
}

// ListThreadSecretMeta returns entrusted secret metadata for threadID.
func (s *Service) ListThreadSecretMeta(ctx context.Context, threadID int64) ([]messagingports.MessageSecretMetaRaw, error) {
	return s.stores.ThreadMessagesContext.ListThreadSecretMeta(ctx, threadID)
}

func (s *Service) ListThreadReactionsRaw(ctx context.Context, threadID int64) ([]domain.Reaction, error) {
	return s.stores.ThreadMessagesContext.ListThreadReactionsRaw(ctx, threadID)
}
