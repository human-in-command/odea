package orchestration

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// TestConnectorConfigAccountsWireBytes freezes the exact JSON wire bytes for
// Batch 1A connector responses after moving those DTOs and closed enums to
// shared/apiv3.
func TestConnectorConfigAccountsWireBytes(t *testing.T) {
	t.Parallel()

	ts := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	resetAt := ts.Add(5 * time.Hour)
	accID := int64(42)
	maxSlots := 4
	availSlots := 3
	avail := true
	warm := true
	util := 37.5
	sessID := int64(99)

	t.Run("connector_config", func(t *testing.T) {
		inst := InstallationToJSON(domain.Installation{
			ID:               1,
			MachineID:        2,
			MachineName:      "sentinel",
			Tool:             "claude-code",
			Version:          "2.1.0",
			ToolAccountID:    &accID,
			Capabilities:     []byte(`{"present":{"a":true}}`),
			MeasuredAt:       &ts,
			TestedMinVersion: "2.0.0",
			TestedMaxVersion: "2.2.0",
			CompatStatus:     domain.CompatStatusSupported,
			Accounts: []domain.InstallationAccount{{
				ToolAccountID:  accID,
				Models:         []byte(`["opus"]`),
				MaxSlots:       &maxSlots,
				AvailableSlots: &availSlots,
				Available:      &avail,
				Status:         string(domain.InstallationAccountStatusReady),
				Warm:           &warm,
				MeasuredAt:     &ts,
			}},
		})
		tools := choiceStateMap(map[string]string{"claude-code": domain.ChoiceStateConfirmed})
		roots := choiceStateMap(map[string]string{"/repo": domain.ChoiceStateConfirmed})
		toolAccs := choiceStateMap(map[string]string{"anthropic:1": domain.ChoiceStateExcluded})
		repos := choiceStateMap(map[string]string{"/repo/a": domain.ChoiceStateConfirmed})
		trusted := choiceStateMap(map[string]string{"/repo": domain.ChoiceStateConfirmed})
		resp := apiv3.ConnectorConfigResponse{
			Machine:      "sentinel",
			Account:      "alice",
			Version:      "5",
			Tools:        tools,
			Roots:        roots,
			ToolAccounts: toolAccs,
			Repositories: repos,
			TrustedRoots: trusted,
			Choices: apiv3.ConnectorChoices{
				Tools:        tools,
				Roots:        roots,
				ToolAccounts: toolAccs,
				Repositories: repos,
				TrustedRoots: trusted,
			},
			Folders:        []string{"/repo/a"},
			Installations:  []apiv3.Installation{inst},
			PublicationKey: "pk-1",
			ServedVersion:  "1.2.3",
			Confirmed:      true,
		}
		got, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"machine":"sentinel","account":"alice","version":"5","tools":{"claude-code":"confirmed"},"roots":{"/repo":"confirmed"},"tool_accounts":{"anthropic:1":"excluded"},"repositories":{"/repo/a":"confirmed"},"trusted_roots":{"/repo":"confirmed"},"choices":{"tools":{"claude-code":"confirmed"},"roots":{"/repo":"confirmed"},"tool_accounts":{"anthropic:1":"excluded"},"repositories":{"/repo/a":"confirmed"},"trusted_roots":{"/repo":"confirmed"}},"folders":["/repo/a"],"installations":[{"id":1,"machine_id":2,"machine":"sentinel","tool":"claude-code","version":"2.1.0","tool_account_id":42,"capabilities":{"present":{"a":true}},"measured_at":"2026-12-20T10:00:00Z","tested_min_version":"2.0.0","tested_max_version":"2.2.0","compat_status":"supported","accounts":[{"tool_account_id":42,"models":["opus"],"max_slots":4,"available_slots":3,"available":true,"status":"ready","warm":true,"measured_at":"2026-12-20T10:00:00Z"}]}],"publication_key":"pk-1","served_version":"1.2.3","confirmed":true}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("connector_installations", func(t *testing.T) {
		inst := InstallationToJSON(domain.Installation{
			ID:           3,
			MachineID:    2,
			MachineName:  "sentinel",
			Tool:         "codex",
			CompatStatus: domain.CompatStatusUnknown,
		})
		got, err := json.Marshal(apiv3.ConnectorInstallationsResponse{
			Installations: []apiv3.Installation{inst},
			Items:         []apiv3.Installation{inst},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"installations":[{"id":3,"machine_id":2,"machine":"sentinel","tool":"codex","version":null,"tool_account_id":null,"capabilities":null,"measured_at":null,"tested_min_version":null,"tested_max_version":null,"compat_status":"unknown"}],"items":[{"id":3,"machine_id":2,"machine":"sentinel","tool":"codex","version":null,"tool_account_id":null,"capabilities":null,"measured_at":null,"tested_min_version":null,"tested_max_version":null,"compat_status":"unknown"}]}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("put_tool_accounts", func(t *testing.T) {
		qw := QuotaWindowToJSON(domain.QuotaWindow{
			ID:            7,
			ToolAccountID: 42,
			Scope:         "all",
			WindowName:    "5h",
			Utilization:   &util,
			ResetsAt:      &resetAt,
			MeasuredAt:    ts,
			Source:        "connector",
			Reliability:   domain.QuotaReliabilityOfficial,
			Machine:       "sentinel",
		})
		got, err := json.Marshal(apiv3.PutToolAccountsResponse{
			ToolAccounts: []apiv3.ToolAccountSaved{{
				ID:         42,
				Provider:   "anthropic",
				Label:      "Claude",
				Quotas:     []apiv3.QuotaWindow{qw},
				NextReadAt: httpx.NullableTimeStr(&resetAt),
				Error:      httpx.NullableStrPtr(""),
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"tool_accounts":[{"id":42,"provider":"anthropic","label":"Claude","quotas":[{"id":7,"tool_account_id":42,"scope":"all","window":"5h","window_name":"5h","utilization":37.5,"resets_at":"2026-12-20T15:00:00Z","measured_at":"2026-12-20T10:00:00Z","source":"connector","reliability":"official","machine":"sentinel","level":"open"}],"next_read_at":"2026-12-20T15:00:00Z","error":null}]}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("out_of_credit_turns_and_usage", func(t *testing.T) {
		ooc := apiv3.OutOfCreditResponse{
			Recorded:         true,
			Provider:         "anthropic",
			Scope:            "all",
			Window:           "5h",
			SessionID:        &sessID,
			AutoSwitch:       true,
			FailoverEligible: true,
		}
		got, err := json.Marshal(ooc)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"recorded":true,"provider":"anthropic","scope":"all","window":"5h","session_id":99,"auto_switch_on_unavailable":true,"failover_eligible":true}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}

		tf, err := json.Marshal(apiv3.TurnFailureResponse{Said: true, Wait: true})
		if err != nil {
			t.Fatal(err)
		}
		if string(tf) != `{"said":true,"wait":true}` {
			t.Fatalf("turn failure got %s", tf)
		}

		tsResp, err := json.Marshal(apiv3.TurnSuccessResponse{OK: true})
		if err != nil {
			t.Fatal(err)
		}
		if string(tsResp) != `{"ok":true}` {
			t.Fatalf("turn success got %s", tsResp)
		}

		cu, err := json.Marshal(apiv3.CommandUsageAcceptedResponse{Accepted: 3})
		if err != nil {
			t.Fatal(err)
		}
		if string(cu) != `{"accepted":3}` {
			t.Fatalf("command usage got %s", cu)
		}

		_ = orchestrationapp.ConnectorConfigView{}
	})
}
