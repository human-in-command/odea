package ui

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestEnrichQuotaAccess(t *testing.T) {
	t.Parallel()
	checked := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	acc := quotaAccount{subscription: domain.ToolAccount{ID: 7, Provider: "anthropic", AccessMode: domain.AccessModeLogin}}
	entry := &quotaAccountItem{}
	enrichQuotaAccess(entry, acc, []domain.MachineSnapshot{{
		ID: 3, Name: "alpha", Online: true,
		Observed: []domain.MachineAccountAccess{{
			ToolAccountID: 7, State: domain.AccessStateExpired, ReasonCode: domain.AccessReasonLoginExpired, CheckedAt: checked,
		}},
	}})

	if len(entry.MachineAccess) != 1 {
		t.Fatalf("access = %+v", entry.MachineAccess)
	}
	got := entry.MachineAccess[0]
	if got.MachineID != 3 || got.MachineName != "alpha" || got.State != domain.AccessStateExpired ||
		got.ReasonCode == nil || *got.ReasonCode != domain.AccessReasonLoginExpired ||
		got.CheckedAt == nil || got.ReconnectTool != nil {
		t.Fatalf("access = %+v", got)
	}
	if entry.MeasurementCapabilities.BalanceRead != domain.CapabilityAnswerNo {
		t.Fatalf("capabilities = %+v", entry.MeasurementCapabilities)
	}
}
