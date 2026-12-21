package httpapi

import (
	"encoding/json"
	"testing"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"time"

	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestSrvAnyBatch5WireParity(t *testing.T) {
	t.Parallel()

	t.Run("actionToJSON and handoffToJSON nullable and enum fields", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		act := actionToJSON(domain.Action{
			ID:              1,
			Type:            "launch",
			RequesterKind:   domain.RequesterKindAgent,
			RequesterHandle: "a@m1",
			State:           domain.ActionStateRequested,
			Parameters:      []byte(`{"z":2,"a":1}`),
			RequestedAt:     ts,
		})
		if act.FinishedAt != nil {
			t.Fatalf("expected nil FinishedAt, got %v", act.FinishedAt)
		}
		if act.State != domain.ActionStateRequested {
			t.Fatalf("state = %q, want requested", act.State)
		}

		h := handoffToJSON(domain.Handoff{
			ID:              2,
			SessionID:       3,
			AgentID:         4,
			State:           domain.HandoffStateNote,
			RequesterKind:   domain.RequesterKindHuman,
			RequesterHandle: "louis",
			TriggerKind:     domain.HandoffTriggerManual,
			RequestedAt:     ts,
		}, &domain.HandoffReturnStatus{State: domain.HandoffReturnExpected})
		if h.Reason != nil || h.HandoffNote != nil || h.DueAt != nil || h.SeenAt != nil {
			t.Fatalf("expected nil optional fields in handoff: %+v", h)
		}
		if h.Feedback == nil || h.Feedback.State != domain.HandoffReturnExpected {
			t.Fatalf("unexpected feedback: %+v", h.Feedback)
		}
	})

	t.Run("toolAccountViewToJSON billing_tier_override and nullable fields", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		view := toolAccountViewToJSON(app.ToolAccountView{
			Account: domain.ToolAccount{
				ID:          1,
				Provider:    "anthropic",
				Label:       "Work",
				Type:        "oauth",
				BillingTier: domain.BillingTierPaid,
				Key:         "k1",
			},
			Quotas: []domain.QuotaWindow{{
				ID:            10,
				ToolAccountID: 1,
				Scope:         "all",
				WindowName:    "5h",
				MeasuredAt:    ts,
				Source:        "connector",
				Reliability:   domain.QuotaReliabilityOfficial,
			}},
			State: domain.CreditStateOK,
		})
		if view.BillingTierOverride != nil || view.BillingTierOverrideAt != nil || view.PreferredTool != nil {
			t.Fatalf("expected nil overrides: %+v", view)
		}
		if view.EffectiveBillingTier != domain.BillingTierPaid {
			t.Fatalf("effective_billing_tier = %q, want paid", view.EffectiveBillingTier)
		}
		if len(view.Quotas) != 1 || view.Quotas[0].ResetsAt != nil || view.Quotas[0].Machine != nil {
			t.Fatalf("unexpected quota window: %+v", view.Quotas)
		}
	})

	t.Run("reconnectStreamToJSON and repositoryEndCheckNoAskJSON", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		rs := reconnectStreamToJSON(domain.ReconnectStream{
			ID:        "r1",
			MachineID: 5,
			Tool:      "claude",
			Step:      domain.ReconnectStepLink,
			CreatedAt: ts,
			UpdatedAt: ts,
		})
		if rs.URL != nil || rs.UserCode != nil || rs.Code != nil || rs.Message != nil || rs.FinishedAt != nil {
			t.Fatalf("expected nil optional reconnect fields: %+v", rs)
		}
		got, err := json.Marshal(apiv3.RepositoryEndCheckResponse{Ask: false, Reason: "clean", Question: nil})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"ask":false,"reason":"clean","question":null}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("installationAccountInputs preserves nil, empty slice, and two items", func(t *testing.T) {
		in := []rawInstallationAccount{
			{AccountKey: "nil-models", Models: nil},
			{AccountKey: "empty-models", Models: []json.RawMessage{}},
			{AccountKey: "two-models", Models: []json.RawMessage{
				json.RawMessage(`"claude-sonnet"`),
				json.RawMessage(`{"id":"claude-opus","rank":1}`),
			}},
		}
		out := installationAccountInputs(in)
		if len(out) != 3 {
			t.Fatalf("len = %d, want 3", len(out))
		}
		if out[0].Models != nil {
			t.Fatalf("out[0].Models = %#v, want nil", out[0].Models)
		}
		if out[1].Models == nil || len(out[1].Models) != 0 {
			t.Fatalf("out[1].Models = %#v, want non-nil empty slice", out[1].Models)
		}
		if len(out[2].Models) != 2 || out[2].Models[0] != "claude-sonnet" {
			t.Fatalf("out[2].Models = %#v, want 2 decoded items", out[2].Models)
		}
		m1, ok := out[2].Models[1].(map[string]any)
		if !ok || m1["id"] != "claude-opus" || m1["rank"] != float64(1) {
			t.Fatalf("out[2].Models[1] = %#v, want map with id and rank", out[2].Models[1])
		}
	})
}

func TestSrvAnyBatch4DocumentsWireParity(t *testing.T) {
	t.Parallel()

	t.Run("deckInboxPageJSON next_cursor null and string", func(t *testing.T) {
		cursor := "o25"
		got, err := json.Marshal([]deckInboxPageJSON{
			{Items: []deckInboxItemJSON{}, Total: 0, HasMore: false, NextCursor: nil},
			{Items: []deckInboxItemJSON{}, Total: 30, HasMore: true, NextCursor: &cursor},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `[{"items":[],"total":0,"has_more":false,"next_cursor":null,"counts":{"for_me":0,"to_decide":0,"notes":0,"filed":0,"archived":0,"new":0}},{"items":[],"total":30,"has_more":true,"next_cursor":"o25","counts":{"for_me":0,"to_decide":0,"notes":0,"filed":0,"archived":0,"new":0}}]`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("contenthttp.ProposalToJSON and contenthttp.ProposalDetailToJSON secret_like and enums", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		p := domain.BlockProposal{
			ID:          1,
			BlockID:     2,
			DeckID:      3,
			ThreadID:    4,
			Operation:   domain.ProposalOperationEdit,
			VersionBase: 1,
			State:       domain.ProposalStateOpen,
			Author:      domain.ActorIdentity{Name: "alice", Machine: "m1"},
			At:          ts,
		}
		gotResp, err := json.Marshal(contenthttp.ProposalToJSON(p).SecretLike)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotResp) != "[]" {
			t.Fatalf("proposal secret_like = %s, want []", gotResp)
		}
		gotDetail, err := json.Marshal(contenthttp.ProposalDetailToJSON(p, 1, nil, nil).SecretLike)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotDetail) != "[]" {
			t.Fatalf("proposal detail secret_like = %s, want []", gotDetail)
		}
		nonEmpty := contenthttp.ProposalResponse{SecretLike: []string{"clef-a", "clef b"}}
		gotNonEmpty, err := json.Marshal(nonEmpty.SecretLike)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotNonEmpty) != `["clef-a","clef b"]` {
			t.Fatalf("proposal secret_like = %s, want [\"clef-a\",\"clef b\"]", gotNonEmpty)
		}
	})
}
