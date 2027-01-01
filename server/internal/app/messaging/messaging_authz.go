package messaging

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type resolvedActorIdentity struct {
	agentID   int64
	sessionID *int64
	userID    *int64
	handle    string
}

type resolvedTarget struct {
	agentID     int64
	sessionID   *int64
	machineID   int64
	ownerUserID int64
	agentName   string
	agentType   string
	handle      string
	sessionRole string
	redirect    *domain.SessionRedirect
}

func (t resolvedTarget) displayRef() string {
	base := t.handle
	if idx := strings.IndexByte(base, '#'); idx >= 0 {
		base = base[:idx]
	}
	if role := strings.TrimSpace(t.sessionRole); role != "" {
		return base + "#" + role
	}
	return t.handle
}

func isHumanAgentType(agentType string) bool {
	return domain.IsHumanAgentType(agentType)
}

// CanReadThread applies the thread read authorization. An access refusal is (false, nil); a
// storage error is returned, so callers fail closed.
func (s *Service) CanReadThread(ctx context.Context, actor domain.Actor, threadID int64) (bool, error) {
	_, _, err := s.loadAuthorizedThreadWithJoin(ctx, actor, threadID, false, true)
	if err == nil {
		return true, nil
	}
	var ref *domain.Refusal
	if errors.As(err, &ref) ||
		errors.Is(err, domain.ErrNotFound) ||
		errors.Is(err, domain.ErrForbidden) ||
		errors.Is(err, domain.ErrUnauthorized) {
		return false, nil
	}
	return false, err
}

// AuthorizeThreadRead returns the refusal GetThread would give actor, without loading the
// thread's detail. Nil means readable.
func (s *Service) AuthorizeThreadRead(ctx context.Context, actor domain.Actor, threadID int64) error {
	_, _, err := s.loadAuthorizedThread(ctx, actor, threadID, false)
	return err
}

// ThreadReadAccess: a refusal is no access with a nil error; a storage error is returned, so
// callers fail closed. Machine and gateway actors get none.
func (s *Service) ThreadReadAccess(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadReadAccess, error) {
	if actor.Kind != domain.ActorSession && actor.Kind != domain.ActorOperator {
		return domain.NoThreadReadAccess(), nil
	}
	_, part, err := s.loadAuthorizedThreadWithJoin(ctx, actor, threadID, false, true)
	if err != nil {
		var ref *domain.Refusal
		if errors.As(err, &ref) ||
			errors.Is(err, domain.ErrNotFound) ||
			errors.Is(err, domain.ErrForbidden) ||
			errors.Is(err, domain.ErrUnauthorized) {
			return domain.NoThreadReadAccess(), nil
		}
		return domain.NoThreadReadAccess(), err
	}
	switch {
	case part != nil:
		return domain.ThreadReadAccess{Level: domain.ThreadReadParticipant, ReadsFrom: part.ReadsFrom}, nil
	case actor.Kind == domain.ActorSession:
		return domain.ThreadReadAccess{Level: domain.ThreadReadFree}, nil
	default:
		return domain.ThreadReadAccess{Level: domain.ThreadReadParticipant}, nil
	}
}

func (s *Service) loadAuthorizedThread(ctx context.Context, actor domain.Actor, threadID int64, requireWrite bool) (domain.Thread, *domain.ThreadParticipant, error) {
	return s.loadAuthorizedThreadWithJoin(ctx, actor, threadID, requireWrite, false)
}

func (s *Service) loadAuthorizedThreadWithJoin(ctx context.Context, actor domain.Actor, threadID int64, requireWrite bool, allowFreeJoin bool) (domain.Thread, *domain.ThreadParticipant, error) {
	if !actor.IsAuthenticated() {
		return domain.Thread{}, nil, domain.ErrUnauthorized
	}
	th, err := s.loadThreadForAuthorization(ctx, threadID)
	if err != nil {
		return domain.Thread{}, nil, err
	}
	if actor.Kind == domain.ActorGateway {
		if actor.GatewayThreadID != th.ID {
			return domain.Thread{}, nil, domain.Forbidden(
				apiv3.CodeOutOfScope,
				"This gateway credential is not authorized for this thread.",
				"Use the thread associated with your gateway token.",
			)
		}
		return th, nil, nil
	}
	// Personal threads are private to their owner; participants-only team threads are hidden from
	// non-participants, liaisons included (404, no enumeration). Rule 12: owners see only admitted participations.
	notFoundErr := func() error { return threadNotFound(threadID) }
	if actor.Kind == domain.ActorSession {
		part, err := s.authorizeSessionThread(ctx, actor, th, allowFreeJoin, notFoundErr)
		if err != nil {
			return domain.Thread{}, nil, err
		}
		return th, part, nil
	}
	if err := s.authorizeOperatorThread(ctx, actor, th, requireWrite, notFoundErr); err != nil {
		return domain.Thread{}, nil, err
	}
	return th, nil, nil
}

func (s *Service) loadThreadForParticipantChange(ctx context.Context, actor domain.Actor, threadID int64) (domain.Thread, error) {
	if actor.Kind == domain.ActorOperator {
		return s.loadThreadForStateChange(ctx, domain.ThreadStateFromInterface, actor, threadID, domain.ThreadActionManageParticipants)
	}
	thread, _, err := s.loadAuthorizedThread(ctx, actor, threadID, true)
	if err != nil {
		return domain.Thread{}, err
	}
	if actor.Kind != domain.ActorSession {
		return domain.Thread{}, refuseActorWithoutIdentity()
	}
	return thread, nil
}

func (s *Service) loadThreadForAuthorization(ctx context.Context, threadID int64) (domain.Thread, error) {
	th, err := s.stores.ThreadQueries.GetThread(ctx, threadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Thread{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Thread %d was not found.", threadID),
				"Verify the thread ID and retry.",
			)
		}
		return domain.Thread{}, err
	}
	return th, nil
}

func (s *Service) authorizeSessionThread(ctx context.Context, actor domain.Actor, th domain.Thread, allowFreeJoin bool, notFoundErr func() error) (*domain.ThreadParticipant, error) {
	admitted, err := s.sessionThreadAdmitted(ctx, actor, th)
	if err != nil {
		return nil, err
	}
	if !admitted {
		return nil, notFoundErr()
	}
	return s.findSessionThreadParticipant(ctx, actor, th, allowFreeJoin)
}

func (s *Service) sessionThreadAdmitted(ctx context.Context, actor domain.Actor, th domain.Thread) (bool, error) {
	switch th.Scope {
	case domain.ThreadScopePersonal:
		return th.OwnerUserID != nil && *th.OwnerUserID == actor.UserID, nil
	case domain.ThreadScopeTeam:
		if th.TeamID == nil || *th.TeamID <= 0 || actor.AgentID <= 0 {
			return false, nil
		}
		if actor.SessionID > 0 {
			sid := actor.SessionID
			ok, err := s.stores.Availability.HasActiveLiaisonAvailability(ctx, actor.AgentID, *th.TeamID, &sid, "any")
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return s.stores.ThreadGrants.HasActiveThreadAgentGrant(ctx, th.ID, actor.AgentID)
	default:
		return false, nil
	}
}

func (s *Service) findSessionThreadParticipant(ctx context.Context, actor domain.Actor, th domain.Thread, allowFreeJoin bool) (*domain.ThreadParticipant, error) {
	var part *domain.ThreadParticipant
	if actor.AgentID > 0 {
		sid := actor.SessionID
		p, found, err := s.stores.ParticipantReads.FindParticipant(ctx, th.ID, actor.AgentID, &sid)
		if err != nil {
			return nil, err
		}
		if found {
			part = &p
		}
	}
	participantsOnly := th.Scope == domain.ThreadScopeTeam && th.TeamVisibility == "participants"
	if part != nil || (allowFreeJoin && th.Access == domain.ThreadAccessFree && !participantsOnly) {
		return part, nil
	}
	if allowFreeJoin {
		letsIn, err := s.planLetsIn(ctx, actor, th.ID)
		if err != nil || letsIn {
			return nil, err
		}
	}
	return nil, s.outsideThreadError(ctx, actor, th)
}

func (s *Service) authorizeOperatorThread(ctx context.Context, actor domain.Actor, th domain.Thread, requireWrite bool, notFoundErr func() error) error {
	sees, err := s.operatorSeesThread(ctx, actor, th)
	if err != nil {
		return err
	}
	if !sees {
		return notFoundErr()
	}
	if requireWrite && actor.Kind == domain.ActorMachine {
		return domain.Forbidden(
			apiv3.CodeSessionRequired,
			"An active session header is required to write in a thread.",
			"Provide X-Odea-Session alongside X-Odea-Token.",
		)
	}
	return nil
}

func (s *Service) operatorSeesThread(ctx context.Context, actor domain.Actor, th domain.Thread) (bool, error) {
	switch th.Scope {
	case domain.ThreadScopePersonal:
		return domain.CanReadWorkingResource(domain.WorkingReadTeamThread, domain.WorkingReadRelation{
			Owner: th.OwnerUserID != nil && *th.OwnerUserID == actor.UserID,
		}), nil
	case domain.ThreadScopeTeam:
		return s.operatorSeesTeamThread(ctx, actor, th)
	default:
		return false, nil
	}
}

func (s *Service) operatorSeesTeamThread(ctx context.Context, actor domain.Actor, th domain.Thread) (bool, error) {
	if th.TeamID == nil || *th.TeamID <= 0 || actor.UserID <= 0 {
		return false, nil
	}
	participantsOnly := th.TeamVisibility == "participants"
	if !participantsOnly {
		isMember, err := s.stores.TeamMembership.IsTeamMember(ctx, *th.TeamID, actor.UserID)
		if err != nil {
			return false, err
		}
		if domain.CanReadWorkingResource(domain.WorkingReadTeamThread, domain.WorkingReadRelation{
			TeamMember:           isMember,
			TeamParticipantsOnly: participantsOnly,
		}) {
			return true, nil
		}
	}
	isHumanPart, err := s.stores.ThreadGrants.UserIsHumanParticipantInThread(ctx, th.ID, actor.UserID)
	if err != nil {
		return false, err
	}
	isAdmittedAgent := false
	if !isHumanPart {
		isAdmittedAgent, err = s.stores.ThreadGrants.UserHasAdmittedAgentInThread(ctx, th.ID, actor.UserID)
		if err != nil {
			return false, err
		}
	}
	return domain.CanReadWorkingResource(domain.WorkingReadTeamThread, domain.WorkingReadRelation{
		Participant:          isHumanPart || isAdmittedAgent,
		TeamParticipantsOnly: participantsOnly,
	}), nil
}

func (s *Service) resolveActorIdentity(ctx context.Context, actor domain.Actor, now time.Time) (resolvedActorIdentity, error) {
	switch actor.Kind {
	case domain.ActorSession:
		if actor.AgentID <= 0 || actor.SessionID <= 0 {
			return resolvedActorIdentity{}, domain.Forbidden(
				apiv3.CodeSessionRequired,
				"A valid session is required for this operation.",
				"Declare a session and pass X-Odea-Session.",
			)
		}
		sid := actor.SessionID
		handle := actor.Handle()
		if handle == "" {
			read, err := s.stores.AgentIdentity.GetAgentHandle(ctx, actor.AgentID)
			if err != nil && !errors.Is(err, domain.ErrNotFound) {
				return resolvedActorIdentity{}, err
			}
			handle = read
		}
		return resolvedActorIdentity{
			agentID:   actor.AgentID,
			sessionID: &sid,
			handle:    handle,
		}, nil
	case domain.ActorOperator:
		if s.auth == nil || actor.UserID <= 0 {
			return resolvedActorIdentity{}, domain.ErrUnauthorized
		}
		user, err := s.auth.GetUserByID(ctx, actor.UserID)
		if err != nil {
			return resolvedActorIdentity{}, err
		}
		agent, err := s.stores.AgentIdentity.EnsureHumanAgent(ctx, user, now)
		if err != nil {
			return resolvedActorIdentity{}, err
		}
		uid := user.ID
		return resolvedActorIdentity{
			agentID: agent.ID,
			userID:  &uid,
			handle:  domain.FormatHumanHandle(user.Login),
		}, nil
	default:
		return resolvedActorIdentity{}, refuseActorWithoutIdentity()
	}
}

func refuseActorWithoutIdentity() *domain.Refusal {
	return domain.Forbidden(
		apiv3.CodeSessionRequired,
		"An active session or operator account is required for this operation.",
		"Provide X-Odea-Session or an interface session cookie.",
	)
}
