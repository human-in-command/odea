package apiv3

import (
	"encoding/json"
	"testing"
)

func TestBatch1AClosedLists(t *testing.T) {
	t.Parallel()

	for _, s := range AllChoiceStates() {
		if !s.Valid() {
			t.Fatalf("ChoiceState(%q).Valid() = false", s)
		}
	}
	if ChoiceState("detected").Valid() {
		t.Fatal("ChoiceState(detected).Valid() = true, want false")
	}

	for _, s := range AllCompatStatuses() {
		if !s.Valid() {
			t.Fatalf("CompatStatus(%q).Valid() = false", s)
		}
	}
	if CompatStatus("broken").Valid() {
		t.Fatal("CompatStatus(broken).Valid() = true, want false")
	}

	for _, s := range AllInstallationAccountStatuses() {
		if !s.Valid() {
			t.Fatalf("InstallationAccountStatus(%q).Valid() = false", s)
		}
	}
	if InstallationAccountStatus("down").Valid() {
		t.Fatal("InstallationAccountStatus(down).Valid() = true, want false")
	}

	for _, r := range AllQuotaReliabilities() {
		if !r.Valid() {
			t.Fatalf("QuotaReliability(%q).Valid() = false", r)
		}
	}
	if QuotaReliability("guessed").Valid() {
		t.Fatal("QuotaReliability(guessed).Valid() = true, want false")
	}
}

func TestBatch1AResponseRoundTripAndExtraFields(t *testing.T) {
	t.Parallel()

	t.Run("connector_config", func(t *testing.T) {
		raw := []byte(`{
			"machine":"sentinel",
			"account":"alice",
			"version":"7",
			"tools":{"claude-code":"confirmed","codex":"future_choice"},
			"roots":{"/repo":"confirmed"},
			"tool_accounts":{"anthropic:1":"excluded"},
			"repositories":{"/repo/a":"confirmed"},
			"trusted_roots":{"/repo":"confirmed"},
			"choices":{
				"tools":{"claude-code":"confirmed"},
				"roots":{"/repo":"confirmed"},
				"tool_accounts":{"anthropic:1":"excluded"},
				"repositories":{"/repo/a":"confirmed"},
				"trusted_roots":{"/repo":"confirmed"}
			},
			"folders":["/repo/a"],
			"installations":[{
				"id":1,
				"machine_id":2,
				"machine":"sentinel",
				"tool":"claude-code",
				"version":"2.1.0",
				"tool_account_id":null,
				"capabilities":{"present":{}},
				"measured_at":"2026-12-20T10:00:00Z",
				"tested_min_version":"2.0.0",
				"tested_max_version":"2.2.0",
				"compat_status":"supported",
				"accounts":[{
					"tool_account_id":10,
					"models":["opus"],
					"max_slots":4,
					"available_slots":3,
					"available":true,
					"status":"ready",
					"warm":true,
					"measured_at":"2026-12-20T10:00:00Z"
				}]
			}],
			"publication_key":"pk-1",
			"served_version":"1.2.3",
			"confirmed":true,
			"future_field":{"nested":true}
		}`)
		var got ConnectorConfigResponse
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if got.Machine != "sentinel" || got.Account != "alice" || got.Version != "7" || !got.Confirmed {
			t.Fatalf("unexpected config header: %+v", got)
		}
		if got.Tools["codex"] != ChoiceState("future_choice") {
			t.Fatalf("unknown ChoiceState not preserved: %q", got.Tools["codex"])
		}
		if len(got.Installations) != 1 || got.Installations[0].Accounts == nil || len(*got.Installations[0].Accounts) != 1 {
			t.Fatalf("unexpected installations: %+v", got.Installations)
		}
		if _, err := json.Marshal(got); err != nil {
			t.Fatalf("marshal: %v", err)
		}
	})

	t.Run("connector_installations", func(t *testing.T) {
		raw := []byte(`{"installations":[{"id":1,"machine_id":2,"machine":"m","tool":"codex","version":null,"tool_account_id":null,"capabilities":null,"measured_at":null,"tested_min_version":null,"tested_max_version":null,"compat_status":"future_compat"}],"items":[],"extra":1}`)
		var got ConnectorInstallationsResponse
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got.Installations) != 1 || got.Installations[0].CompatStatus != CompatStatus("future_compat") {
			t.Fatalf("unexpected installations: %+v", got)
		}
	})

	t.Run("put_tool_accounts", func(t *testing.T) {
		raw := []byte(`{"tool_accounts":[{"id":5,"provider":"anthropic","label":"Claude","quotas":[{"id":9,"tool_account_id":5,"scope":"all","window":"5h","window_name":"5h","utilization":42.5,"resets_at":null,"measured_at":"2026-12-20T10:00:00Z","source":"connector","reliability":"official","machine":"sentinel"}],"next_read_at":"2026-12-20T10:30:00Z","error":null}],"extra":true}`)
		var got PutToolAccountsResponse
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got.ToolAccounts) != 1 || len(got.ToolAccounts[0].Quotas) != 1 || got.ToolAccounts[0].Quotas[0].Reliability != QuotaReliabilityOfficial {
			t.Fatalf("unexpected tool accounts: %+v", got)
		}
	})

	t.Run("out_of_credit_and_turns_and_usage", func(t *testing.T) {
		var ooc OutOfCreditResponse
		if err := json.Unmarshal([]byte(`{"recorded":true,"provider":"anthropic","scope":"all","window":"5h","session_id":7,"auto_switch_on_unavailable":true,"failover_eligible":true,"extra":1}`), &ooc); err != nil {
			t.Fatal(err)
		}
		if !ooc.Recorded || !ooc.AutoSwitch || !ooc.FailoverEligible || ooc.SessionID == nil || *ooc.SessionID != 7 {
			t.Fatalf("unexpected OutOfCreditResponse: %+v", ooc)
		}

		var tf TurnFailureResponse
		if err := json.Unmarshal([]byte(`{"said":true,"wait":true,"extra":1}`), &tf); err != nil {
			t.Fatal(err)
		}
		if !tf.Said || !tf.Wait {
			t.Fatalf("unexpected TurnFailureResponse: %+v", tf)
		}

		var ts TurnSuccessResponse
		if err := json.Unmarshal([]byte(`{"ok":true,"extra":1}`), &ts); err != nil {
			t.Fatal(err)
		}
		if !ts.OK {
			t.Fatalf("unexpected TurnSuccessResponse: %+v", ts)
		}

		var cu CommandUsageAcceptedResponse
		if err := json.Unmarshal([]byte(`{"accepted":4,"extra":1}`), &cu); err != nil {
			t.Fatal(err)
		}
		if cu.Accepted != 4 {
			t.Fatalf("unexpected CommandUsageAcceptedResponse: %+v", cu)
		}
	})
}
