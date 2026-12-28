package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

const maxEraseReasonRunes = 500

type EraseDocumentOutput struct {
	ID              int64
	ThreadID        int64
	Title           string
	AttachedNotices []uiports.ErasedAttachedNotice
}

type AttachmentEraseOutput struct {
	Name        string
	SHA256Hex   string
	FileRemoved bool
}

func (s *Service) ValidateEraseReason(raw string) (string, error) {
	reason := strings.TrimSpace(raw)
	if reason == "" {
		return "", domain.InvalidInput(
			apiv3.CodeReasonRequired,
			"A reason is required to permanently erase this item.",
			"Provide a non-empty reason.",
			apiv3.FieldProblem{Name: "reason", Problem: "required"},
		)
	}
	if len([]rune(reason)) > maxEraseReasonRunes {
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Reason must be at most %d characters.", maxEraseReasonRunes),
			"Shorten the reason and retry.",
			apiv3.FieldProblem{Name: "reason", Problem: "too_long"},
		)
	}
	return reason, nil
}

// VerifyParticipatingHumanForErase ensures the UI operator is a human participant in an unarchived thread.
func (s *Service) VerifyParticipatingHumanForErase(ctx context.Context, actor domain.Actor, th domain.ThreadSummary) (int64, string, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return 0, "", err
	}
	if th.State == domain.ThreadStateArchived {
		return 0, "", domain.Conflict(
			apiv3.CodeThreadArchived,
			"Items in an archived thread cannot be erased.",
			"Restore the thread before erasing items.",
		)
	}
	agentID, signer, err := s.stores.Erase.FindParticipatingHumanForErase(ctx, th.ID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, "", domain.Forbidden(
				apiv3.CodeHumanNotParticipant,
				fmt.Sprintf("The signed-in user does not participate in thread %d.", th.ID),
				"Join the thread before erasing items from it.",
			)
		}
		return 0, "", err
	}
	return agentID, signer, nil
}

func (s *Service) EraseDocument(ctx context.Context, actor domain.Actor, th domain.ThreadSummary, docID int64, rawReason string) (EraseDocumentOutput, error) {
	reason, err := s.ValidateEraseReason(rawReason)
	if err != nil {
		return EraseDocumentOutput{}, err
	}
	humanAgentID, signer, err := s.VerifyParticipatingHumanForErase(ctx, actor, th)
	if err != nil {
		return EraseDocumentOutput{}, err
	}
	res, err := s.stores.Erase.EraseDocumentTx(ctx, uiports.EraseDocumentParams{
		Thread:       th,
		DocID:        docID,
		HumanAgentID: humanAgentID,
		Signer:       signer,
		Reason:       reason,
		Now:          s.clock.Now().UTC(),
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return EraseDocumentOutput{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Document %d was not found in thread %d.", docID, th.ID),
				"Verify the document identifier.",
			)
		}
		return EraseDocumentOutput{}, err
	}
	return EraseDocumentOutput{
		ID:              docID,
		ThreadID:        th.ID,
		Title:           res.Title,
		AttachedNotices: res.AttachedNotices,
	}, nil
}

// EraseAttachment removes the blob last inside the rows' transaction: a refused write keeps
// the file, a failed removal keeps the rows (#2907). Nil removeBlob: no object store.
func (s *Service) EraseAttachment(
	ctx context.Context,
	actor domain.Actor,
	th domain.ThreadSummary,
	attachmentID int64,
	rawReason string,
	removeBlob func(ctx context.Context, objectKey string) error,
) (AttachmentEraseOutput, error) {
	reason, err := s.ValidateEraseReason(rawReason)
	if err != nil {
		return AttachmentEraseOutput{}, err
	}
	_, signer, err := s.VerifyParticipatingHumanForErase(ctx, actor, th)
	if err != nil {
		return AttachmentEraseOutput{}, err
	}
	row, err := s.stores.Erase.LoadAttachmentForErase(ctx, th.ID, attachmentID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AttachmentEraseOutput{}, domain.NotFound(
				apiv3.CodeAttachmentMissing,
				fmt.Sprintf("Attachment %d was not found in thread %d.", attachmentID, th.ID),
				"Verify the attachment identifier.",
			)
		}
		return AttachmentEraseOutput{}, err
	}
	name, err := domain.DecryptAttachmentName(s.secretKeys, th.ID, row.ContentKeyID, row.Name)
	if err != nil {
		return AttachmentEraseOutput{}, fmt.Errorf("decrypt attachment %d name: %w", attachmentID, err)
	}
	params := uiports.MarkAttachmentErasedParams{
		ThreadID:     th.ID,
		AttachmentID: attachmentID,
		MessageID:    row.MessageID,
		Signer:       signer,
		Reason:       reason,
		Now:          s.clock.Now().UTC(),
	}
	out := AttachmentEraseOutput{Name: name, SHA256Hex: row.SHA256Hex}
	if row.ObjectKey != "" && removeBlob != nil {
		params.BeforeCommit = func(txCtx context.Context) error {
			if err := removeBlob(txCtx, row.ObjectKey); err != nil {
				return fmt.Errorf("delete attachment %d object %q: %w", attachmentID, row.ObjectKey, err)
			}
			out.FileRemoved = true
			return nil
		}
	}
	if err := s.stores.Erase.MarkAttachmentErasedTx(ctx, params); err != nil {
		return AttachmentEraseOutput{}, err
	}
	return out, nil
}

// EraseMessage permanently erases an authored message and any associated secret plaintexts.
func (s *Service) EraseMessage(ctx context.Context, actor domain.Actor, th domain.ThreadSummary, messageID int64, rawReason string) (uiports.EraseMessageResult, error) {
	reason, err := s.ValidateEraseReason(rawReason)
	if err != nil {
		return uiports.EraseMessageResult{}, err
	}
	_, signer, err := s.VerifyParticipatingHumanForErase(ctx, actor, th)
	if err != nil {
		return uiports.EraseMessageResult{}, err
	}
	res, err := s.stores.Erase.EraseMessageTx(ctx, uiports.EraseMessageParams{
		ThreadID:  th.ID,
		MessageID: messageID,
		Signer:    signer,
		Reason:    reason,
		Now:       s.clock.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return uiports.EraseMessageResult{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Message %d was not found in thread %d.", messageID, th.ID),
				"Verify the message identifier.",
			)
		case errors.Is(err, domain.ErrConflict):
			return uiports.EraseMessageResult{}, domain.Conflict(
				apiv3.CodeSystemLine,
				"System lines cannot be erased.",
				"Only authored messages can be erased.",
			)
		default:
			return uiports.EraseMessageResult{}, err
		}
	}
	return res, nil
}
