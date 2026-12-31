package ui

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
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

func TestEnrichQuotaAccessNamesOnlyToolsAnEntrustWouldStop(t *testing.T) {
	t.Parallel()
	const keeps = `{"accepted_access":[{"provider":"openrouter","access_mode":"api_key","delivery":"tool_managed"}]}`
	const injects = `{"accepted_access":[{"provider":"openrouter","access_mode":"api_key","delivery":"per_process_env"}]}`
	machines := []domain.MachineSnapshot{
		{ID: 3, Name: "alpha", Online: true, Installations: []domain.Installation{
			{Tool: "opencode", Capabilities: []byte(keeps)},
			{Tool: "pi", Capabilities: []byte(injects)},
		}},
		{ID: 4, Name: "beta", Online: true, Installations: []domain.Installation{
			{Tool: "codex", Capabilities: []byte(keeps)},
		}},
	}
	declared := apiv3.Capabilities{Machines: map[string]json.RawMessage{"alpha": nil}}
	external := domain.ToolAccount{ID: 9, Provider: "openrouter", AccessMode: domain.AccessModeAPIKey, CredentialCustody: domain.CredentialCustodyExternalTool}

	entry := &quotaAccountItem{}
	enrichQuotaAccess(entry, quotaAccount{subscription: external, caps: declared}, machines)
	if len(entry.EntrustStopsTools) != 1 || entry.EntrustStopsTools[0] != "opencode" {
		t.Fatalf("entrust stops = %v, want [opencode]", entry.EntrustStopsTools)
	}

	kept := external
	kept.CredentialCustody = domain.CredentialCustodyOdeaManaged
	entry = &quotaAccountItem{}
	enrichQuotaAccess(entry, quotaAccount{subscription: kept, caps: declared}, machines)
	if entry.EntrustStopsTools == nil || len(entry.EntrustStopsTools) != 0 {
		t.Fatalf("a key Odea holds stops nothing, got %v", entry.EntrustStopsTools)
	}
}
