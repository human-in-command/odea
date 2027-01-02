package messaging

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

type addressedCrew struct {
	party  domain.PlanParty
	opener domain.SeatedOpener
	found  bool
}

func (s *Service) lockAddressedCrews(ctx context.Context, actor domain.Actor, author resolvedActorIdentity, recipients []string) (map[int64]addressedCrew, error) {
	if s.stores.SeatAddresses == nil {
		return nil, nil
	}
	var crewIDs []int64
	for _, raw := range recipients {
		seat, isSeat := domain.ParseSeatAddress(raw)
		if isSeat {
			crewIDs = append(crewIDs, seat.CrewID)
		}
	}
	if len(crewIDs) == 0 {
		return nil, nil
	}
	slices.Sort(crewIDs)
	crewIDs = slices.Compact(crewIDs)
	locked := make(map[int64]addressedCrew, len(crewIDs))
	for _, crewID := range crewIDs {
		party, ownerUserID, err := s.partyOfSeatRequest(ctx, actor, crewID)
		if err != nil {
			return nil, err
		}
		if party == "" {
			locked[crewID] = addressedCrew{}
			continue
		}
		opener, found, err := s.stores.SeatAddresses.FindAddressedCrew(ctx, crewID, ownerUserID, author.writerSession())
		if err != nil {
			return nil, err
		}
		locked[crewID] = addressedCrew{party: party, opener: opener, found: found}
	}
	return locked, nil
}

func (s *Service) resolveSeatRecipient(ctx context.Context, input PostMessageInput, address string, locked map[int64]addressedCrew, loader *lazyPostParts) (resolvedTarget, bool, error) {
	seat, isSeat := domain.ParseSeatAddress(address)
	if !isSeat || s.stores.SeatAddresses == nil {
		return resolvedTarget{}, false, nil
	}
	crew := locked[seat.CrewID]
	if !crew.found {
		return resolvedTarget{}, true, domain.RefuseSeatAddressHere(address)
	}
	opener := crew.opener
	opener.Seat = seat.Key
	parts, err := loader.load(ctx)
	if err != nil {
		return resolvedTarget{}, true, err
	}
	answered, err := s.answeredSession(ctx, input)
	if err != nil {
		return resolvedTarget{}, true, err
	}
	receiver, err := opener.ReceiverHere(domain.SeatRequest{Address: address, Party: crew.party, Present: participatingSessions(parts), AnsweredSession: answered})
	if err != nil {
		return resolvedTarget{}, true, err
	}
	index := slices.IndexFunc(parts, func(part domain.ThreadParticipant) bool { return isOfSession(part, receiver.SessionID) })
	return targetOfParticipant(parts[index]), true, nil
}

func (s *Service) partyOfSeatRequest(ctx context.Context, actor domain.Actor, crewID int64) (domain.PlanParty, int64, error) {
	ownerUserID, found, err := s.stores.SeatAddresses.FindCrewOwner(ctx, crewID)
	if err != nil || !found {
		return "", 0, err
	}
	if ownerUserID == actor.UserID {
		return domain.PlanPartyOwnerAgents, ownerUserID, nil
	}
	teams, err := s.stores.SeatAddresses.ListSharingTeams(ctx, actor.UserID, ownerUserID)
	if err != nil || len(teams) == 0 {
		return "", 0, err
	}
	return domain.PlanPartyOutside, ownerUserID, nil
}

func (s *Service) spareSeatColleagues(ctx context.Context, threadID int64, author resolvedActorIdentity, input PostMessageInput, parts []domain.ThreadParticipant) ([]domain.ThreadParticipant, error) {
	if s.stores.SeatAddresses == nil {
		return parts, nil
	}
	crew, isStanding, err := s.stores.SeatAddresses.FindStandingCrew(ctx, threadID)
	if err != nil || !isStanding {
		return parts, err
	}
	opener, found, err := s.stores.SeatAddresses.FindAddressedCrew(ctx, crew.CrewID, crew.OwnerUserID, author.writerSession())
	if err != nil || !found {
		return parts, err
	}
	answered, err := s.answeredSession(ctx, input)
	if err != nil {
		return nil, err
	}
	spared := opener.SessionsToSpare(participatingSessions(parts), answered)
	return slices.DeleteFunc(slices.Clone(parts), func(part domain.ThreadParticipant) bool {
		return part.SessionID != nil && slices.Contains(spared, *part.SessionID)
	}), nil
}

func (s *Service) answeredSession(ctx context.Context, input PostMessageInput) (int64, error) {
	if input.ReplyTo == nil {
		return 0, nil
	}
	return s.stores.SeatAddresses.FindAuthorSession(ctx, *input.ReplyTo)
}

func (author resolvedActorIdentity) writerSession() int64 {
	if author.sessionID == nil {
		return 0
	}
	return *author.sessionID
}

func participatingSessions(parts []domain.ThreadParticipant) []int64 {
	var sessions []int64
	for _, part := range parts {
		if part.SessionID != nil {
			sessions = append(sessions, *part.SessionID)
		}
	}
	return sessions
}

func isOfSession(part domain.ThreadParticipant, sessionID int64) bool {
	return part.SessionID != nil && *part.SessionID == sessionID
}

func targetOfParticipant(part domain.ThreadParticipant) resolvedTarget {
	return resolvedTarget{
		agentID: part.AgentID, sessionID: part.SessionID, machineID: part.MachineID, ownerUserID: part.OwnerUserID,
		agentName: part.AgentName, agentType: part.AgentType, handle: part.Ref(), sessionRole: part.SessionRole,
	}
}
