package httpapi

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/app"
	"odea/server/internal/domain"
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
		got, err := json.Marshal(repositoryEndCheckNoAskJSON{Ask: false, Reason: "clean", Question: nil})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"ask":false,"reason":"clean","question":null}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})
}
