package messaging

import (
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// validatePostReplyFile requires the answered file to be one the author sees on
// the replied message. The refusal is the same whether the file exists
// elsewhere or not.
func (s *Service) validatePostReplyFile(ctx context.Context, replyTo *int64, defaulted bool, readsFrom int64, fileID *int64) error {
	if fileID == nil {
		return nil
	}
	refusal := domain.NotFound(
		apiv3.CodeNotFound,
		"No such file on the message you reply to.",
		"Send reply_to with one of the files of that message, or leave reply_to_file out.",
	)
	if replyTo == nil || defaulted {
		return refusal
	}
	parent, err := s.stores.MessageReads.GetMessage(ctx, *replyTo)
	if err != nil {
		return err
	}
	files, err := s.stores.MessageReads.ListMessageFiles(ctx, []int64{parent.ID})
	if err != nil {
		return err
	}
	target := domain.ReplyTarget{
		ParentID:      parent.ID,
		FileID:        *fileID,
		ReadsFrom:     readsFrom,
		ParentDeleted: parent.DeletedAt != nil,
		ParentHidden:  parent.ArchivedAt != nil,
	}
	if domain.SeenReplyFile(target, files[parent.ID]) == nil {
		return refusal
	}
	return nil
}

func (s *Service) ListSeenReplyFiles(ctx context.Context, actor domain.Actor, msgIDs []int64) (map[int64]domain.ReplyFile, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	files, err := s.stores.MessagePayloadData.ListSeenReplyFiles(ctx, msgIDs, actor.AgentID, actor.SessionID)
	if err != nil {
		return nil, err
	}
	for mid, rf := range files {
		if rf.ContentKeyID != nil && rf.ThreadID > 0 {
			name, derr := domain.DecryptAttachmentName(s.secretKeys, rf.ThreadID, rf.ContentKeyID, rf.Name)
			if derr != nil {
				return nil, derr
			}
			rf.Name = name
			files[mid] = rf
		}
	}
	return files, nil
}
