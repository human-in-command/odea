package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// AttachmentArchiveResult holds the stored state of an attachment after an
// archive or restore request.
type AttachmentArchiveResult struct {
	Already    bool
	Archived   bool
	ArchivedAt *time.Time
	ArchivedBy *string
	ID         int64
	Name       string
	ThreadID   int64
}

// ArchiveAttachment archives or restores an attachment in threadID.
// When actor is a session, only the uploader may toggle archive state.
func (s *Service) ArchiveAttachment(
	ctx context.Context,
	actor domain.Actor,
	threadID, attID, actorAgentID int64,
	by string,
	archive bool,
) (AttachmentArchiveResult, error) {
	if err := s.RequireDocumentEditor(ctx, actor, threadID); err != nil {
		return AttachmentArchiveResult{}, err
	}
	target, err := s.stores.AttachmentArchive.GetAttachmentArchiveTarget(ctx, threadID, attID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AttachmentArchiveResult{}, domain.NotFound(
				apiv3.CodeAttachmentMissing,
				fmt.Sprintf("Attachment %d was not found in thread %d.", attID, threadID),
				"Verify the attachment identifier.",
			)
		}
		return AttachmentArchiveResult{}, err
	}
	if actor.Kind == domain.ActorSession && target.CreatedBy != actorAgentID {
		return AttachmentArchiveResult{}, domain.Forbidden(
			apiv3.RefusalCode("not_uploader"),
			"Only the uploader or workspace operator can archive or restore this attachment.",
			"Ask the uploader to archive or restore the attachment.",
		)
	}
	name, err := domain.DecryptAttachmentName(s.secretKeys, threadID, target.ContentKeyID, target.Name)
	if err != nil {
		return AttachmentArchiveResult{}, fmt.Errorf("decrypt attachment %d name: %w", attID, err)
	}
	already := (target.ArchivedAt != nil) == archive
	if !already {
		var newAt *time.Time
		var newBy *string
		if archive {
			now := s.clock.Now().UTC()
			newAt = &now
			newBy = &by
		}
		if err := s.stores.AttachmentArchive.UpdateAttachmentArchiveState(ctx, threadID, attID, newAt, newBy); err != nil {
			return AttachmentArchiveResult{}, err
		}
		target.ArchivedAt = newAt
		target.ArchivedBy = newBy
	}
	return AttachmentArchiveResult{
		Already:    already,
		Archived:   target.ArchivedAt != nil,
		ArchivedAt: target.ArchivedAt,
		ArchivedBy: target.ArchivedBy,
		ID:         attID,
		Name:       name,
		ThreadID:   threadID,
	}, nil
}
