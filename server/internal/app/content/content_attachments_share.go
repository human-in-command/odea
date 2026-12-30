package content

import (
	"context"
	"errors"

	"odea/server/internal/domain"
)

// ShareAttachment posts, in destinationID, a message that carries a file the
// author reads in sourceID. It returns the attachment and that message's ID.
func (s *Service) ShareAttachment(ctx context.Context, actor domain.Actor, destinationID, sourceID, attID int64) (domain.Attachment, int64, error) {
	thread, agentID, sessionID, err := s.requireThreadWriter(ctx, actor, destinationID)
	if err != nil {
		return domain.Attachment{}, 0, err
	}
	if sourceID == destinationID {
		return domain.Attachment{}, 0, domain.AttachmentShareSameThreadRefusal()
	}
	att, err := s.readShareSource(ctx, actor, sourceID, attID)
	if err != nil {
		return domain.Attachment{}, 0, err
	}
	if att.ThreadID == destinationID {
		return domain.Attachment{}, 0, domain.AttachmentShareSameThreadRefusal()
	}

	now := s.clock.Now().UTC()
	var msgID int64
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		id, err := s.stores.ThreadMessages.AppendThreadMessage(
			txCtx, thread, domain.MessageKindMessage, &agentID, sessionID, nil, nil,
			domain.SharedAttachmentText(sourceID, att), nil, nil, nil, now,
		)
		if err != nil {
			return err
		}
		msgID = id
		return s.stores.AttachmentShare.ShareAttachment(txCtx, msgID, att.ID)
	})
	if err != nil {
		return domain.Attachment{}, 0, err
	}
	return att, msgID, nil
}

// readShareSource reads the file in the source thread; every refusal becomes
// the same one.
func (s *Service) readShareSource(ctx context.Context, actor domain.Actor, sourceID, attID int64) (domain.Attachment, error) {
	if _, err := s.requireThreadReadable(ctx, actor, sourceID); err != nil {
		var refusal *domain.Refusal
		if errors.As(err, &refusal) {
			return domain.Attachment{}, domain.AttachmentShareSourceRefusal()
		}
		return domain.Attachment{}, err
	}
	att, err := s.stores.Attachments.GetAttachment(ctx, sourceID, attID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Attachment{}, domain.AttachmentShareSourceRefusal()
	}
	if err != nil {
		return domain.Attachment{}, err
	}
	if att.ArchivedAt != nil {
		return domain.Attachment{}, domain.AttachmentShareSourceRefusal()
	}
	if err := s.decryptAttachment(&att); err != nil {
		return domain.Attachment{}, err
	}
	return att, nil
}
