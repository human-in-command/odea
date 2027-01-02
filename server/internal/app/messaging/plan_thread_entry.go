package messaging

import (
	"context"
	"errors"

	"odea/server/internal/domain"
)

type invitedReading struct {
	from            int64
	note            string
	warningCode     domain.InviteWarningCode
	replacesWaiting bool
}

func (s *Service) lockThreadEntries(ctx context.Context, threadID int64) error {
	if err := s.stores.ThreadWrites.LockThread(ctx, threadID); err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	return nil
}

func (s *Service) planThreadEntry(ctx context.Context, threadID, sessionID int64) (domain.PlanThreadEntry, error) {
	if s.stores.PlanThreadEntries == nil {
		return domain.PlanThreadEntry{}, nil
	}
	entry, _, err := s.stores.PlanThreadEntries.FindPlanThreadEntry(ctx, threadID, sessionID)
	if err != nil {
		return domain.PlanThreadEntry{}, domain.Unavailable(err)
	}
	return entry, nil
}

func (s *Service) planLetsIn(ctx context.Context, actor domain.Actor, threadID int64) (bool, error) {
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return false, nil
	}
	entry, err := s.planThreadEntry(ctx, threadID, actor.SessionID)
	return err == nil && entry.LetsIn(actor), err
}

func (s *Service) joinedReadsFrom(ctx context.Context, actor domain.Actor, threadID int64, present *domain.ThreadParticipant) (int64, error) {
	if s.stores.PlanThreadEntries == nil || actor.Kind != domain.ActorSession {
		return 0, nil
	}
	entry, err := s.planThreadEntry(ctx, threadID, actor.SessionID)
	if err != nil || (entry.Approval.IsLinked && (present != nil || entry.LetsIn(actor))) {
		return entry.JoinedReadsFrom(actor, present), err
	}
	readsFrom, err := s.stores.PlanThreadEntries.FindAgentReadsFrom(ctx, threadID, actor.AgentID, actor.SessionID)
	if err != nil {
		return 0, domain.Unavailable(err)
	}
	return readsFrom, nil
}

func (s *Service) invitedReading(ctx context.Context, actor domain.Actor, thread domain.Thread, target resolvedTarget, hasHistory bool) (invitedReading, error) {
	invitation := domain.ThreadInvitation{
		HasHistory: hasHistory, AccountID: target.ownerUserID, IsPerson: isHumanAgentType(target.agentType),
	}
	if thread.LastMessageID != nil {
		invitation.FirstNewMessageID = *thread.LastMessageID + 1
	}
	entry, err := s.planThreadEntry(ctx, thread.ID, lineSessionID(target.sessionID))
	if err != nil {
		return invitedReading{}, err
	}
	if !entry.Approval.IsLinked {
		return invitedReading{from: entry.InvitedReadsFrom(invitation)}, nil
	}
	invitation.IsFromOwner = actor.Kind == domain.ActorOperator && actor.UserID == entry.OwnerUserID
	present, isPresent, err := s.stores.ParticipantReads.FindParticipant(ctx, thread.ID, target.agentID, target.sessionID)
	if err != nil {
		return invitedReading{}, err
	}
	if isPresent {
		invitation.Present = &present
	}
	from := entry.InvitedReadsFrom(invitation)
	code, note := invitation.HistoryWarning(from)
	return invitedReading{from: from, note: note, warningCode: code, replacesWaiting: invitation.IsFromOwner}, nil
}
