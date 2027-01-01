package launch

import (
	"context"
	"fmt"
	"strings"

	"odea/server/internal/domain"
)

// Only a launch naming its tool or model is refused on exhaustion: the automatic
// choice already avoids it. A standing availability launch names neither in the
// request, like Odea's own picks.
func launchNamesExplicitChoice(in LaunchSessionInput) bool {
	if in.AvailabilityID != nil && *in.AvailabilityID > 0 {
		return false
	}
	if in.ToolAccountID != nil && *in.ToolAccountID > 0 {
		return true
	}
	tool := strings.TrimSpace(in.Tool)
	if tool != "" && !strings.EqualFold(tool, "auto") {
		return true
	}
	return !domain.IsToolOwnPick(in.Model)
}

// checkLaunchNotExhausted (#912) runs after the quadruplet, so a model named alone is
// judged on the chosen installation's provider; confirm_exhausted passes it. An
// unknown quota never blocks; a failed quota read does: it says nothing about it.
func (s *Service) checkLaunchNotExhausted(ctx context.Context, actor domain.Actor, in LaunchSessionInput, rc launchRefusalContext, sel launchSelection, snap launchMachineSnapshot) error {
	if !launchNamesExplicitChoice(in) || in.ConfirmExhausted || sel.AccountID == nil {
		return nil
	}
	var acc *domain.ToolAccount
	for i := range snap.ownerAccounts {
		if snap.ownerAccounts[i].ID == *sel.AccountID {
			acc = &snap.ownerAccounts[i]
			break
		}
	}
	if acc == nil {
		return nil
	}
	quotas, err := s.stores.Quotas.ListQuotasByOwner(ctx, actor.UserID)
	if err != nil {
		return fmt.Errorf("list quotas for owner %d: %w", actor.UserID, err)
	}
	if ref := domain.CheckAccountNotExhausted(*acc, sel.Tool, sel.Model, quotas, s.clock.Now().UTC()); ref != nil {
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return ref
	}
	return nil
}
