package messaging

import (
	"context"
	"slices"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func prepareSeatInput(input CreateThreadInput) (CreateThreadInput, error) {
	if !namesSeat(input.Participants) {
		return input, nil
	}
	isFree := input.Access != "" && input.Access != domain.ThreadAccessInvitation
	if refusal := domain.RefuseSeatAddressMix(len(input.Participants), input.WithoutMe, input.Template != "", isFree); refusal != nil {
		return input, refusal
	}
	input.Access = domain.ThreadAccessInvitation
	return input, nil
}

func namesSeat(addresses []string) bool {
	return slices.ContainsFunc(addresses, func(address string) bool {
		_, isSeat := domain.ParseSeatAddress(address)
		return isSeat
	})
}

func (s *Service) readSeatOpening(ctx context.Context, actor domain.Actor, creator resolvedActorIdentity, input CreateThreadInput, goal string, now time.Time) (domain.TemplateOpening, error) {
	address := input.Participants[0]
	seat, _ := domain.ParseSeatAddress(address)
	ownerUserID, found, err := s.stores.SeatAddresses.FindCrewOwner(ctx, seat.CrewID)
	if err != nil {
		return domain.TemplateOpening{}, err
	}
	if !found {
		return domain.TemplateOpening{}, domain.RefuseUnknownAgent(address)
	}
	if ownerUserID != actor.UserID {
		return s.readOutsideOpening(ctx, actor, creator, input, seat, ownerUserID, now)
	}
	if input.TeamID != nil && *input.TeamID > 0 {
		return domain.TemplateOpening{}, domain.RefuseSeatAddressTeam()
	}
	var writerSessionID int64
	if creator.sessionID != nil {
		writerSessionID = *creator.sessionID
	}
	opener, found, err := s.stores.SeatAddresses.FindAddressedCrew(ctx, seat.CrewID, ownerUserID, writerSessionID)
	if err != nil {
		return domain.TemplateOpening{}, err
	}
	if !found {
		return domain.TemplateOpening{}, domain.RefuseUnknownAgent(address)
	}
	opener.Seat = seat.Key
	if opener.IsInside || actor.Kind == domain.ActorOperator {
		return opener.ReachSeat(goal)
	}
	return opener.OpenAtSeat(domain.PlanPartyOwnerAgents, goal, now)
}

func (s *Service) readOutsideOpening(ctx context.Context, actor domain.Actor, creator resolvedActorIdentity, input CreateThreadInput, seat domain.AddressedSeat, ownerUserID int64, now time.Time) (domain.TemplateOpening, error) {
	unknown := domain.RefuseUnknownAgent(input.Participants[0])
	if creator.sessionID == nil {
		return domain.TemplateOpening{}, unknown
	}
	teams, err := s.stores.SeatAddresses.ListSharingTeams(ctx, actor.UserID, ownerUserID)
	if err != nil {
		return domain.TemplateOpening{}, err
	}
	if input.TeamID != nil && *input.TeamID > 0 {
		teams = slices.DeleteFunc(teams, func(teamID int64) bool { return teamID != *input.TeamID })
	}
	if len(teams) == 0 {
		return domain.TemplateOpening{}, unknown
	}
	teamID, mayOpen, err := s.teamToOpenIn(ctx, creator, teams)
	if err != nil {
		return domain.TemplateOpening{}, err
	}
	if !mayOpen {
		return domain.TemplateOpening{}, refuseTeamOpening()
	}
	opener, found, err := s.stores.SeatAddresses.FindAddressedCrew(ctx, seat.CrewID, ownerUserID, *creator.sessionID)
	if err != nil {
		return domain.TemplateOpening{}, err
	}
	if !found {
		return domain.TemplateOpening{}, unknown
	}
	opener.Seat = seat.Key
	opening, err := opener.OpenAtSeat(domain.PlanPartyOutside, input.Goal, now)
	opening.TeamID = &teamID
	return opening, err
}

func (s *Service) teamToOpenIn(ctx context.Context, creator resolvedActorIdentity, teams []int64) (int64, bool, error) {
	for _, teamID := range teams {
		mayOpen, err := s.stores.Availability.HasActiveLiaisonAvailability(ctx, creator.agentID, teamID, creator.sessionID, "open")
		if err != nil || mayOpen {
			return teamID, mayOpen, err
		}
	}
	return 0, false, nil
}

func refuseTeamOpening() *domain.Refusal {
	return domain.NotFound(
		apiv3.CodeTeamAccess,
		"No team with that name is open to you.",
		"Grant an active open-direction liaison availability for this session before opening a team thread.",
	)
}

func (s *Service) resolveOpeningTargets(txCtx context.Context, actor domain.Actor, in CreateThreadInput, creator resolvedActorIdentity, opening domain.TemplateOpening, scope string, ownerUserID, teamID *int64) ([]resolvedTarget, []domain.SessionRedirect, error) {
	if opening.IsForOutside {
		return enteringTargets(opening), nil, nil
	}
	return s.resolveCreateThreadTargets(txCtx, actor, in, creator, scope, ownerUserID, teamID)
}

func enteringTargets(opening domain.TemplateOpening) []resolvedTarget {
	targets := make([]resolvedTarget, 0, len(opening.Entering))
	for _, entering := range opening.Entering {
		targets = append(targets, resolvedTarget{
			agentID: entering.AgentID, sessionID: &entering.SessionID, ownerUserID: opening.CrewOwner, handle: entering.Address,
		})
	}
	return targets
}

func (s *Service) admitEntering(ctx context.Context, threadID int64, opening domain.TemplateOpening, now time.Time) error {
	if !opening.IsForOutside {
		return nil
	}
	for _, entering := range opening.Entering {
		if err := s.stores.ThreadGrants.GrantThreadAgent(ctx, threadID, entering.AgentID, opening.CrewOwner, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) refuseOtherSessionOfCrew(ctx context.Context, actor domain.Actor, address string, thread domain.Thread, target resolvedTarget) error {
	if thread.Scope != domain.ThreadScopeTeam || thread.TeamID == nil || isHumanAgentType(target.agentType) || target.ownerUserID == actor.UserID || s.stores.StructureOrigins == nil {
		return nil
	}
	audience, err := s.stores.StructureOrigins.GetThreadCrewAudience(ctx, thread.ID, actor.SessionID)
	if err != nil || audience == nil || audience.OwnerUserID != target.ownerUserID {
		return err
	}
	isReachable, err := s.stores.Availability.HasActiveLiaisonAvailability(ctx, target.agentID, *thread.TeamID, target.sessionID, "listen")
	if err != nil || isReachable {
		return err
	}
	return domain.RefuseUnknownAgent(address)
}

func (s *Service) refuseAgentWidening(ctx context.Context, actor domain.Actor, threadID int64) error {
	if actor.Kind == domain.ActorOperator || s.stores.StructureOrigins == nil {
		return nil
	}
	audience, err := s.stores.StructureOrigins.GetThreadCrewAudience(ctx, threadID, actor.SessionID)
	if err != nil || audience == nil || !audience.IsForOutside {
		return err
	}
	return domain.RefuseAgentWidening()
}
