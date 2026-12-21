package messaging

import (
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) verifyParticipantAdmission(
	ctx context.Context,
	threadID int64,
	scope string,
	ownerUserID *int64,
	teamID *int64,
	target resolvedTarget,
) error {
	switch scope {
	case domain.ThreadScopeTeam:
		return s.verifyTeamParticipantAdmission(ctx, threadID, teamID, target)
	case domain.ThreadScopePersonal:
		if ownerUserID == nil || target.ownerUserID != *ownerUserID {
			return domain.Forbidden(
				apiv3.CodeOutOfScope,
				"Only agents owned by the thread owner can participate in a personal thread.",
				"Open a team thread to collaborate with teammates or their available agents.",
			)
		}
		return nil
	}
	return nil
}

// verifyTeamParticipantAdmission verifies team membership or availability.
func (s *Service) verifyTeamParticipantAdmission(ctx context.Context, threadID int64, teamID *int64, target resolvedTarget) error {
	if teamID == nil || *teamID <= 0 {
		return domain.Forbidden(
			apiv3.CodeOutOfScope,
			"Team thread is missing a valid team scope.",
			"Select a valid team for this thread.",
		)
	}
	if isHumanAgentType(target.agentType) {
		if target.ownerUserID <= 0 {
			return domain.Forbidden(
				apiv3.CodeOutOfScope,
				"This user is not a member of the thread's team.",
				"Only members of the team can participate in a team thread.",
			)
		}
		isMember, err := s.stores.TeamMembership.IsTeamMember(ctx, *teamID, target.ownerUserID)
		if err != nil {
			return err
		}
		if !isMember {
			return domain.Forbidden(
				apiv3.CodeOutOfScope,
				"This user is not a member of the thread's team.",
				"Only members of the team can participate in a team thread.",
			)
		}
		return nil
	}
	available, err := s.teamAgentAvailability(ctx, threadID, teamID, target)
	if err != nil {
		return err
	}
	if !available {
		return domain.Forbidden(
			apiv3.CodeOutOfScope,
			"This agent does not have an active availability for this team.",
			"Grant an active team availability for this agent before adding it to a team thread.",
		)
	}
	return nil
}

// teamAgentAvailability reports whether a non-human target agent has an
// active team availability or a thread agent grant.
func (s *Service) teamAgentAvailability(ctx context.Context, threadID int64, teamID *int64, target resolvedTarget) (bool, error) {
	var available bool
	if target.sessionID != nil && *target.sessionID > 0 {
		var err error
		available, err = s.stores.Availability.HasActiveLiaisonAvailability(ctx, target.agentID, *teamID, target.sessionID, "listen")
		if err != nil {
			return false, err
		}
	} else {
		lsid, _, _, ended, found, err := s.stores.Availability.GetActiveListeningLiaison(ctx, target.agentID, *teamID)
		if err != nil {
			return false, err
		}
		if found && lsid == nil && !ended {
			available = true
		}
	}
	if !available && threadID > 0 {
		var err error
		available, err = s.stores.ThreadGrants.HasActiveThreadAgentGrant(ctx, threadID, target.agentID)
		if err != nil {
			return false, err
		}
	}
	return available, nil
}
