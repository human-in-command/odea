package domain

import (
	"strings"
	"time"

	"odea/shared/apiv3"
)

type AccountAvailabilityInput struct {
	Suspended   bool
	KeyUnusable bool
	Local       bool
	LocalSlots  []InstallationAccount
	LocalActive int
	Connected   bool
	AwaitsTool  bool
	PausedUntil *time.Time
	Windows     []AvailabilityWindow
	Now         time.Time
}

func AccountAvailability(facts AccountAvailabilityInput) (AvailabilityReason, *time.Time) {
	if facts.Suspended {
		return AvailabilitySuspended, nil
	}
	if facts.KeyUnusable {
		return AvailabilityKeyUnusable, nil
	}
	if facts.Local {
		return localAvailability(facts.LocalSlots, facts.LocalActive), nil
	}
	if !facts.Connected && facts.AwaitsTool {
		return AvailabilityToolUnconfirmed, nil
	}
	metered := hasMeter(facts.Windows)
	if !metered && !facts.Connected {
		return AvailabilityUnconnected, nil
	}
	if facts.PausedUntil != nil && facts.PausedUntil.After(facts.Now) {
		return AvailabilityPaused, facts.PausedUntil
	}
	reason, resetsAt := mainScopeState(facts.Windows, facts.Now)
	if reason == AvailabilityReady && !metered {
		reason = AvailabilityUnmeasured
	}
	return reason, resetsAt
}

func localAvailability(bindings []InstallationAccount, active int) AvailabilityReason {
	out := AvailabilityOffline
	for _, b := range bindings {
		if ok, _ := LocalAccountHasCapacity(b, active); ok {
			return AvailabilityReady
		}
		status := strings.ToLower(strings.TrimSpace(b.Status))
		full := b.AvailableSlots != nil && *b.AvailableSlots <= 0 ||
			b.MaxSlots != nil && *b.MaxSlots > 0 && active >= *b.MaxSlots
		if status != "offline" && (status == "busy" || full && (status == "ready" || b.Available != nil && *b.Available)) {
			out = AvailabilityBusy
		}
	}
	return out
}

func MachineServesAccount(state string, code apiv3.QuotaReadCode) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "excluded", "absent", "removed":
		return false
	}
	return code != apiv3.QuotaReadAuthFailed && code != apiv3.QuotaReadNoMachine
}
