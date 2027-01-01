package launch

import (
	"context"
	"strings"

	"odea/server/internal/domain"
)

func (s *Service) checkPausedRole(ctx context.Context, actor domain.Actor, in LaunchSessionInput) (int64, *domain.Refusal, error) {
	if !in.GuardPausedRole {
		return 0, nil, nil
	}
	role := strings.TrimSpace(in.Role)
	var holders []domain.RoleHolder
	if in.ThreadID > 0 && role != "" {
		found, err := s.stores.Launches.ListRoleHolders(ctx, actor.UserID, in.ThreadID, role)
		if err != nil {
			return 0, nil, err
		}
		holders = found
	}
	replaced, refusal := domain.CheckRoleTakeover(domain.RoleTakeover{Role: role, Replaces: in.Replaces, Confirmed: in.ConfirmPausedRole}, holders)
	return replaced, refusal, nil
}
