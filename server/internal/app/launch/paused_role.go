package launch

import (
	"context"
	"strings"

	"odea/server/internal/domain"
)

func (s *Service) checkPausedRole(ctx context.Context, actor domain.Actor, input LaunchSessionInput) (int64, *domain.Refusal, error) {
	if !input.GuardPausedRole {
		return 0, nil, nil
	}
	role := strings.TrimSpace(input.Role)
	var holders []domain.RoleHolder
	if input.ThreadID > 0 && role != "" {
		found, err := s.stores.Launches.ListRoleHolders(ctx, actor.UserID, input.ThreadID, role)
		if err != nil {
			return 0, nil, err
		}
		holders = found
	}
	replaced, refusal := domain.CheckRoleTakeover(role, input.Replaces, input.ConfirmPausedRole, holders)
	return replaced, refusal, nil
}
