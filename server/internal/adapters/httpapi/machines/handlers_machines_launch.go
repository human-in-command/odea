package machines

import (
	"context"
	"slices"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// LaunchMachineFacts is what a launch offer says of each machine of ownerUserID
// besides what the launch checks: connected or not, sessions at work, load. A
// figure whose read failed stays unknown.
func (h *Handler) LaunchMachineFacts(ctx context.Context, ownerUserID int64) ([]domain.LaunchMachineFacts, error) {
	if h.deps.Machines == nil {
		return nil, domain.Unavailable(nil)
	}
	snap, err := h.deps.Machines.GetMachinesOverviewSnapshot(ctx, false, ownerUserID)
	if err != nil {
		return nil, domain.ReadFailed(err)
	}
	now := h.deps.Clock.Now().UTC()
	loads, _ := h.machinesLoad(ctx, now, snap)
	out := make([]domain.LaunchMachineFacts, 0, len(snap.Machines))
	for _, mr := range snap.Machines {
		detail := snap.DetailsByMachine[mr.ID]
		out = append(out, domain.LaunchMachineFacts{
			Name:           mr.Name,
			Offline:        h.launchMachineOffline(detail, len(mr.Capabilities) > 0),
			SessionsAtWork: h.sessionsAtWork(ctx, detail),
			Load:           loads[mr.ID],
		})
	}
	return out, nil
}

// launchMachineOffline is the machines screen's rule. A machine whose activity
// could not be read is not said offline.
func (h *Handler) launchMachineOffline(detail machinesapp.MachineOverviewDetail, declared bool) bool {
	if detail.TokenActivity.AccessCut || !declared {
		return true
	}
	last := detail.TokenActivity.LastUsedAt
	for _, inst := range detail.Installations {
		last = httpx.NewestTime(last, inst.MeasuredAt)
	}
	if httpx.ConnectorAlive(last, h.deps.Clock.Now().UTC()) {
		return false
	}
	return !slices.Contains(detail.Unread, apiv3.UnreadPartTokenActivity) &&
		!slices.Contains(detail.Unread, apiv3.UnreadPartInstallations)
}

// sessionsAtWork counts the open sessions of a machine that are busy now, nil
// when it cannot be read.
func (h *Handler) sessionsAtWork(ctx context.Context, detail machinesapp.MachineOverviewDetail) *int {
	if slices.Contains(detail.Unread, apiv3.UnreadPartOpenSessions) {
		return nil
	}
	n := 0
	if len(detail.OpenSessions) == 0 {
		return &n
	}
	if h.deps.Ephemeral == nil {
		return nil
	}
	ids := make([]int64, 0, len(detail.OpenSessions))
	for _, s := range detail.OpenSessions {
		ids = append(ids, s.SessionID)
	}
	presences, err := h.deps.Ephemeral.GetPresences(ctx, ids)
	if err != nil {
		return nil
	}
	now := h.deps.Clock.Now().UTC()
	for _, p := range presences {
		if domain.SessionBusy(domain.PresenceFacts{
			InTurn:        p.InTurn,
			ActivityState: p.ActivityState,
			ActivityAt:    p.ActivityAt,
			LastSeenAt:    p.LastSeenAt,
		}, now) {
			n++
		}
	}
	return &n
}
