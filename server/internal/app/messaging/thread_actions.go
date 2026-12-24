package messaging

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

// RenameThreadParityResult holds the outcome of a parity thread rename.
type RenameThreadParityResult struct {
	Goal            string
	Renamed         bool
	SystemMessageID *int64
}

// ThreadAccessParityResult holds the outcome of a parity thread access change.
type ThreadAccessParityResult struct {
	Access  domain.ThreadAccess
	Changed bool
}

// MessageHideResult holds the outcome of hiding or unhiding a message.
type MessageHideResult struct {
	Changed bool
	Target  messagingports.MessageHideTarget
}

// RenameThreadParity checks rename permissions and updates the thread subject,
// emitting a system event message when the subject actually changes.
func (s *Service) RenameThreadParity(
	ctx context.Context,
	actor domain.Actor,
	th domain.ThreadSummary,
	threadID int64,
	subj string,
) (RenameThreadParityResult, error) {
	if th.State == domain.ThreadStateArchived {
		return RenameThreadParityResult{}, domain.Conflict(
			apiv3.CodeThreadArchived,
			"Archived threads cannot be renamed.",
			"Choose an active thread.",
		)
	}
	info, err := s.stores.ThreadMetadataActions.GetThreadRenameInfo(ctx, threadID)
	if err != nil {
		return RenameThreadParityResult{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
	}
	canRename := actor.Kind == domain.ActorOperator || actor.CanAdmin() ||
		(actor.AgentID > 0 && actor.AgentID == info.CreatedBy) ||
		(actor.AgentID > 0 && info.MandateHolder != nil && actor.AgentID == *info.MandateHolder)
	if !canRename {
		return RenameThreadParityResult{}, domain.Forbidden(
			apiv3.CodeNotOwner,
			"Only the thread creator, mandate holder, or an operator can rename this thread.",
			"Ask the thread creator, mandate holder, or an operator to rename it.",
		)
	}
	res := RenameThreadParityResult{Goal: info.Goal}
	if th.Subject != subj {
		if err := s.stores.ThreadMetadataActions.RenameThreadSubject(ctx, threadID, subj); err != nil {
			return RenameThreadParityResult{}, err
		}
		renameEvent, eventData, evErr := domain.EncodeEventFields(domain.RenamedEvent{
			Actor: domain.EventActorOf(actor, actor.Handle()), New: subj, Old: th.Subject,
		})
		if evErr != nil {
			return RenameThreadParityResult{}, fmt.Errorf("encode rename event: %w", evErr)
		}
		content := fmt.Sprintf("Thread renamed to %q.", subj)
		if th.TeamID == nil && actor.Handle() != "" {
			content = fmt.Sprintf("Thread renamed to %q by %s.", subj, actor.Handle())
		}
		sysMsgID := s.stores.ThreadMetadataActions.InsertThreadParitySystemMessage(
			ctx, th, content, renameEvent, eventData, s.clock.Now().UTC(),
		)
		res.Renamed = true
		res.SystemMessageID = &sysMsgID
	}
	return res, nil
}

// NormalizeThreadAccessMode maps accepted spellings to a closed domain.ThreadAccess value.
func NormalizeThreadAccessMode(raw string) (string, error) {
	acc := strings.TrimSpace(strings.ToLower(raw))
	if acc == "open" || acc == "libre" {
		acc = domain.ThreadAccessFree
	}
	if !domain.ThreadAccess(acc).Valid() {
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			"access must be 'free' or 'invitation'.",
			"Provide a valid access mode.",
		)
	}
	return acc, nil
}

// SetThreadAccessParity validates thread access permissions and updates threads.access.
func (s *Service) SetThreadAccessParity(
	ctx context.Context,
	actor domain.Actor,
	th domain.ThreadSummary,
	threadID int64,
	acc string,
) (ThreadAccessParityResult, error) {
	if th.State == domain.ThreadStateArchived {
		return ThreadAccessParityResult{}, domain.Conflict(
			apiv3.CodeThreadArchived,
			"Messages in archived threads cannot be hidden or unhidden.",
			"Choose an active thread.",
		)
	}
	info, err := s.stores.ThreadMetadataActions.GetThreadAccessInfo(ctx, threadID)
	if err != nil {
		return ThreadAccessParityResult{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
	}
	if info.State == domain.ThreadStateArchived {
		return ThreadAccessParityResult{}, domain.Conflict(
			apiv3.CodeThreadArchived,
			"Archived threads cannot have their access mode modified.",
			"Choose an active thread.",
		)
	}
	canChange := actor.Kind == domain.ActorOperator || actor.CanAdmin() ||
		(actor.AgentID > 0 && actor.AgentID == info.CreatedBy)
	if !canChange {
		return ThreadAccessParityResult{}, domain.Forbidden(
			apiv3.CodeNotOwner,
			"Only the thread creator or an operator can change thread access.",
			"Ask the thread creator or an operator to update thread access.",
		)
	}
	if info.Scope == "team" && acc == domain.ThreadAccessFree {
		return ThreadAccessParityResult{}, domain.Conflict(
			apiv3.CodeTeamAccess,
			"A team thread is never open-access: entry is only via an availability or an invitation.",
			"Leave the thread on 'invitation'.",
		)
	}
	if info.Access == acc {
		return ThreadAccessParityResult{Access: domain.ThreadAccess(acc)}, nil
	}
	if err := s.stores.ThreadMetadataActions.SetThreadAccessMode(ctx, threadID, acc); err != nil {
		return ThreadAccessParityResult{}, err
	}
	return ThreadAccessParityResult{Access: domain.ThreadAccess(acc), Changed: true}, nil
}

// SetMessageHiddenParity hides or unhides a participant message after checking permissions.
func (s *Service) SetMessageHiddenParity(
	ctx context.Context,
	actor domain.Actor,
	th domain.ThreadSummary,
	threadID, messageID int64,
	hide bool,
) (MessageHideResult, error) {
	if th.State == domain.ThreadStateArchived {
		return MessageHideResult{}, domain.Conflict(
			apiv3.CodeThreadArchived,
			"Messages in archived threads cannot be hidden or unhidden.",
			"Choose an active thread.",
		)
	}
	target, err := s.stores.MessageHide.LoadMessageHideTarget(ctx, threadID, messageID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return MessageHideResult{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Message %d was not found in thread %d.", messageID, threadID),
				"Verify the thread and message identifiers.",
			)
		}
		return MessageHideResult{}, err
	}
	if err := checkHidePermission(actor, th, target); err != nil {
		return MessageHideResult{}, err
	}
	currentlyHidden := target.ArchivedAt != nil
	if target.DeletedAt != nil || currentlyHidden == hide {
		return MessageHideResult{Changed: false, Target: target}, nil
	}
	var newAt *time.Time
	var newBy *string
	if hide {
		now := s.clock.Now().UTC()
		by := hiderName(actor)
		newAt = &now
		newBy = &by
	}
	if err := s.stores.MessageHide.SetMessageHiddenState(ctx, threadID, messageID, newAt, newBy); err != nil {
		return MessageHideResult{}, err
	}
	target.ArchivedAt = newAt
	target.ArchivedBy = newBy
	return MessageHideResult{Changed: true, Target: target}, nil
}

func checkHidePermission(actor domain.Actor, th domain.ThreadSummary, t messagingports.MessageHideTarget) error {
	if t.Kind == "system" || t.AuthorAgent == nil {
		return domain.Conflict(
			apiv3.RefusalCode("system_line"),
			"System lines cannot be hidden or deleted.",
			"Only participant messages can be hidden.",
		)
	}
	allowed := false
	switch actor.Kind {
	case domain.ActorOperator:
		isThreadOwner := th.OwnerUserID != nil && *th.OwnerUserID == actor.UserID
		isMsgAuthor := t.AuthorUserID != nil && *t.AuthorUserID == actor.UserID
		isTeamAdmin := actor.PlatformAdmin && th.TeamID != nil
		allowed = isThreadOwner || isMsgAuthor || isTeamAdmin
	case domain.ActorSession:
		allowed = actor.AgentID > 0 && *t.AuthorAgent == actor.AgentID
	}
	if !allowed {
		return domain.Forbidden(
			apiv3.RefusalCode("not_author"),
			"Only the message author or workspace operator can hide or unhide this message.",
			"Ask the author to hide the message.",
		)
	}
	return nil
}

func hiderName(actor domain.Actor) string {
	if by := actor.Handle(); by != "" {
		return by
	}
	if actor.UserLogin != "" {
		return actor.UserLogin
	}
	return "operator"
}
