package content

import (
	"context"
	"fmt"
)

type AddDeckFileInput struct {
	Place   DepositDeckFileInput
	Upload  UploadAttachmentInput
	Publish func(ctx context.Context, threadID, messageID int64)
}

func (s *Service) AddDeckFile(ctx context.Context, input AddDeckFileInput) (DepositDeckFileResult, error) {
	thread, draft, err := s.storeUpload(ctx, input.Place.Actor, input.Place.ThreadID, input.Upload)
	if err != nil {
		return DepositDeckFileResult{}, err
	}
	var placed DepositDeckFileResult
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		att, err := s.recordAttachment(txCtx, thread, draft, true)
		if err != nil {
			return err
		}
		place := input.Place
		place.AttachmentID = att.ID
		placed, err = s.DepositDeckFile(txCtx, place)
		if err != nil {
			return err
		}
		if err := s.RefreshDeckNature(txCtx, place.Deck.ID); err != nil {
			return fmt.Errorf("refresh nature of deck %d: %w", place.Deck.ID, err)
		}
		return nil
	})
	if err != nil {
		_ = s.objects.Delete(ctx, draft.ObjectKey)
		return DepositDeckFileResult{}, err
	}
	if placed.MsgID > 0 && input.Publish != nil {
		input.Publish(ctx, input.Place.ThreadID, placed.MsgID)
	}
	return placed, nil
}
