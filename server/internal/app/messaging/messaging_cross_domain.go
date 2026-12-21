package messaging

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/domain"
)

// IsConfigured reports whether the messaging service has its core thread store wired.
func (s *Service) IsConfigured() bool {
	return s != nil && s.stores.ThreadQueries != nil
}

// IsTeamThread reports whether threadID belongs to a team scope.
func (s *Service) IsTeamThread(ctx context.Context, threadID int64) (bool, error) {
	if !s.IsConfigured() {
		return false, nil
	}
	th, err := s.stores.ThreadQueries.GetThread(ctx, threadID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return th.Scope == domain.ThreadScopeTeam || (th.TeamID != nil && *th.TeamID > 0), nil
}

// AdmitTeamSession grants thread admission when a launched session's owner is a team member.
func (s *Service) AdmitTeamSession(ctx context.Context, threadID, agentID, ownerUserID int64, now time.Time) error {
	if !s.IsConfigured() || s.stores.TeamMembership == nil {
		return nil
	}
	th, err := s.stores.ThreadQueries.GetThread(ctx, threadID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil || th.TeamID == nil {
		return err
	}
	isMember, err := s.stores.TeamMembership.IsTeamMember(ctx, *th.TeamID, ownerUserID)
	if err != nil || !isMember {
		return err
	}
	return s.stores.ThreadGrants.GrantThreadAgent(ctx, threadID, agentID, ownerUserID, now)
}

// ResolveSoleOpenParticipantThread returns the ID of the caller's sole open
// thread when they participate in exactly one.
func (s *Service) ResolveSoleOpenParticipantThread(ctx context.Context, actor domain.Actor) (int64, bool) {
	if !s.IsConfigured() {
		return 0, false
	}
	threads, _, err := s.stores.ThreadQueries.ListThreads(ctx, domain.ThreadFilter{
		OwnerUserID:          actor.UserID,
		AgentID:              actor.AgentID,
		ParticipantSessionID: actor.SessionID,
		ParticipantOnly:      true,
		State:                domain.ThreadStateOpen,
		Limit:                2,
	})
	if err != nil || len(threads) != 1 {
		return 0, false
	}
	return threads[0].ID, true
}

// LoadThread loads a thread by ID without performing caller authorization.
func (s *Service) LoadThread(ctx context.Context, threadID int64) (domain.Thread, error) {
	return s.stores.ThreadQueries.GetThread(ctx, threadID)
}

// IsTeamMember reports whether userID is a non-guest member of teamID.
func (s *Service) IsTeamMember(ctx context.Context, teamID, userID int64) (bool, error) {
	return s.stores.TeamMembership.IsTeamMember(ctx, teamID, userID)
}

// HasParticipant reports whether agentID (either with sessionID or whole-agent)
// participates in threadID.
func (s *Service) HasParticipant(ctx context.Context, threadID, agentID, sessionID int64) (bool, error) {
	if sessionID > 0 {
		if _, ok, err := s.stores.ParticipantReads.FindParticipant(ctx, threadID, agentID, &sessionID); err != nil {
			return false, err
		} else if ok {
			return true, nil
		}
	}
	_, ok, err := s.stores.ParticipantReads.FindParticipant(ctx, threadID, agentID, nil)
	return ok, err
}

// ListThreadParticipants returns the participants of threadID.
func (s *Service) ListThreadParticipants(ctx context.Context, threadID int64) ([]domain.ThreadParticipant, error) {
	return s.stores.ParticipantReads.ListParticipants(ctx, threadID)
}

// LoadMessage loads a message by ID without performing caller authorization.
func (s *Service) LoadMessage(ctx context.Context, messageID int64) (domain.Message, error) {
	return s.stores.MessageReads.GetMessage(ctx, messageID)
}

// CreateMessageInTx inserts a message inside an active transaction.
func (s *Service) CreateMessageInTx(txCtx context.Context, m domain.Message) (domain.Message, error) {
	return s.stores.MessageWrites.CreateMessage(txCtx, m)
}

// AddReactionInTx inserts a reaction inside an active transaction.
func (s *Service) AddReactionInTx(txCtx context.Context, r domain.Reaction) (domain.Reaction, bool, error) {
	return s.stores.Reactions.AddReaction(txCtx, r)
}

// PostTaskDeliveryMessageInTx persists a task delivery message, bumps thread
// activity, and returns the audience to notify after commit.
func (s *Service) PostTaskDeliveryMessageInTx(txCtx context.Context, th domain.Thread, msg domain.Message, now time.Time) (domain.Message, []int64, []int64, error) {
	created, err := s.stores.MessageWrites.CreateMessage(txCtx, msg)
	if err != nil {
		return domain.Message{}, nil, nil, err
	}
	if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &created.ID, now); err != nil {
		return domain.Message{}, nil, nil, err
	}
	parts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
	if err != nil {
		return domain.Message{}, nil, nil, err
	}
	notifyMach, notifyUsers := collectAudience(th, parts)
	return created, notifyMach, notifyUsers, nil
}

// PublishThreadEvent fans out a thread event after a transaction commits.
func (s *Service) PublishThreadEvent(ctx context.Context, th domain.Thread, machineIDs, userIDs []int64, eventType string, payload map[string]any, at time.Time) {
	s.publishThreadEvent(ctx, th, machineIDs, userIDs, eventType, payload, at)
}
