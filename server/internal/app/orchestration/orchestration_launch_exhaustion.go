package orchestration

// Explicit launches on an exhausted or quota-paused subscription (#912): the
// deterministic 409 of the domain, applied where the account and model are
// resolved. Kept in its own file to stay under the line ceilings.

import (
	"context"
	"fmt"
	"strings"

	"odea/server/internal/domain"
)

// launchNamesExplicitChoice reports whether a launch request names its tool or
// its model: only those are refused on an exhausted subscription, the automatic
// choice already avoids them. A standing availability launch names neither in
// the request (its tool and model come from the availability), like Odea's own
// picks.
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

// checkLaunchNotExhausted refuses (#912) an explicit launch aimed at a
// subscription with no credit left or paused for quota, unless the caller
// confirmed with confirm_exhausted. The check runs once the quadruplet resolved
// the target account and model, so a model named alone is judged on the
// provider of the chosen installation. An unknown quota never blocks; a failed
// quota read does, as an error: it says nothing about the quota.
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
