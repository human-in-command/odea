package messaging

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type threadRename struct {
	threadID    int64
	ownerUserID *int64
	teamID      *int64
	old         string
	subject     string
	content     string
}

func quoted(subject string) string { return fmt.Sprintf("%q", subject) }

func refuseArchivedRename() *domain.Refusal {
	return domain.Conflict(apiv3.CodeThreadArchived, "Archived threads cannot be renamed.", "Choose an active thread.")
}

func threadNotOperable(threadID int64) *domain.Refusal {
	return domain.Forbidden(
		apiv3.CodeThreadNotOperable,
		fmt.Sprintf("Thread %d is not yours: closing, renaming, setting the goal or reopening is reserved to its owner (personal thread) or to the members of its team (team thread).", threadID),
		"Ask its owner or a member of its team.",
	).WithDetail("thread_id", threadID)
}

func (s *Service) writeThreadRename(ctx context.Context, actor domain.Actor, change threadRename) (int64, error) {
	event, data, err := domain.EncodeEventFields(domain.RenamedEvent{
		Actor: domain.EventActorOf(actor, actor.Handle()), New: change.subject, Old: change.old,
	})
	if err != nil {
		return 0, fmt.Errorf("encode rename event: %w", err)
	}
	now := s.clock.Now().UTC()
	var messageID int64
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.observeGesture(txCtx, domain.AskGesture(domain.StructureGestureRenameThread, change.threadID, actor)); err != nil {
			return err
		}
		if err := s.stores.ThreadMetadataActions.RenameThreadSubject(txCtx, change.threadID, change.subject); err != nil {
			return err
		}
		msg, err := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
			ThreadID:    change.threadID,
			OwnerUserID: change.ownerUserID,
			TeamID:      change.teamID,
			Kind:        domain.MessageKindSystem,
			Content:     change.content,
			Event:       event,
			EventData:   data,
			CreatedAt:   now,
		})
		if err != nil {
			return err
		}
		messageID = msg.ID
		return s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, change.threadID, &msg.ID, now)
	})
	return messageID, err
}

type threadAccessChange struct {
	threadID    int64
	ownerUserID *int64
	teamID      *int64
	current     string
	access      string
}

func (s *Service) writeThreadAccess(ctx context.Context, actor domain.Actor, change threadAccessChange) (domain.ThreadAccessOutcome, error) {
	res := domain.ThreadAccessOutcome{Access: domain.ThreadAccess(change.access)}
	if change.current == change.access {
		return res, nil
	}
	event, data, err := domain.EncodeEventFields(domain.AccessChangedEvent{
		Actor: domain.EventActorOf(actor, actor.Handle()),
		From:  domain.ThreadAccess(change.current),
		To:    domain.ThreadAccess(change.access),
	})
	if err != nil {
		return domain.ThreadAccessOutcome{}, fmt.Errorf("encode access_changed event: %w", err)
	}
	content := fmt.Sprintf("Thread access changed from %s to %s.", change.current, change.access)
	now := s.clock.Now().UTC()
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.ThreadMetadataActions.SetThreadAccessMode(txCtx, change.threadID, change.access); err != nil {
			return err
		}
		entry, err := s.planThreadEntry(txCtx, change.threadID, 0)
		if err != nil {
			return err
		}
		if refusal := entry.Approval.CheckAccess(domain.ThreadAccess(change.access)); refusal != nil {
			return refusal
		}
		msg, err := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
			ThreadID:    change.threadID,
			OwnerUserID: change.ownerUserID,
			TeamID:      change.teamID,
			Kind:        domain.MessageKindSystem,
			Content:     content,
			Event:       event,
			EventData:   data,
			CreatedAt:   now,
		})
		if err != nil {
			return err
		}
		return s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, change.threadID, &msg.ID, now)
	})
	if err != nil {
		return domain.ThreadAccessOutcome{}, err
	}
	res.Changed = true
	return res, nil
}
