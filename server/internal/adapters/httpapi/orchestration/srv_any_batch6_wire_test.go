package orchestration

import (
	"encoding/json"
	"testing"
	"time"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestSrvAnyBatch6WireParity(t *testing.T) {
	t.Parallel()

	t.Run("permissionAnswerResponseJSON and decidePermissionResponseJSON", func(t *testing.T) {
		gotAns, err := json.Marshal(apiv3.PermissionAnswerResponse{
			RequestID: "req-1",
			State:     apiv3.PermissionRequestStateOpen,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantAns := `{"request_id":"req-1","state":"open","decision":null,"reason":null,"input_sha256":null,"decided_at":null}`
		if string(gotAns) != wantAns {
			t.Fatalf("got %s, want %s", gotAns, wantAns)
		}

		gotDec, err := json.Marshal(decidePermissionResponseJSON{
			ID:        9,
			RequestID: "req-1",
			State:     domain.PermissionRequestStateAllowed,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantDec := `{"id":9,"request_id":"req-1","state":"allowed","decision":null,"reason":null,"decided_at":null}`
		if string(gotDec) != wantDec {
			t.Fatalf("got %s, want %s", gotDec, wantDec)
		}
	})

	t.Run("toolConnectionSavedJSON nullable fields", func(t *testing.T) {
		got, err := json.Marshal(toolConnectionSavedJSON{
			Tool:      "claude",
			State:     "connected",
			UpdatedAt: "2026-12-19T10:00:00Z",
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"tool":"claude","state":"connected","since":null,"expires_on":null,"reconnect":false,"reason":null,"source":null,"pending":null,"updated_at":"2026-12-19T10:00:00Z"}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("levelsPanelToJSON nullable and enum fields", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		panel := levelsPanelToJSON(orchestrationapp.LevelsPanelView{
			Levels: []orchestrationapp.LevelsPanelLevel{{
				Rank: 1,
				Candidates: []orchestrationapp.LevelsPanelCandidate{{
					Tool:        "claude",
					ModelID:     "sonnet",
					BillingTier: domain.BillingTierPaid,
				}},
			}},
			Accounts: []orchestrationapp.LevelsPanelAccount{{
				ID:          1,
				Provider:    "anthropic",
				Label:       "Work",
				State:       string(domain.ToolAccountModeActive),
				BillingTier: domain.BillingTierPaid,
			}},
			Handoffs: []domain.LevelsPanelHandoff{{
				HandoffID: 3,
				At:        ts,
				Name:      "s1",
				Trigger:   domain.HandoffTriggerAuto,
			}},
			Sessions: []domain.LevelsPanelSession{{
				ID:   4,
				Code: "abcd",
				Name: "dev",
			}},
			EvaluatedAt: ts,
		}, func(*int64) bool { return true }, nil)
		if panel.Levels[0].Candidates[0].RetryAt != nil || panel.Levels[0].Candidates[0].RetryReason != nil {
			t.Fatalf("unexpected candidate retry fields: %+v", panel.Levels[0].Candidates[0])
		}
		if panel.Accounts[0].ResetsAt != nil || panel.Accounts[0].RetryAt != nil || panel.Accounts[0].RetryReason != nil {
			t.Fatalf("unexpected account nullable fields: %+v", panel.Accounts[0])
		}
		if panel.Sessions[0].RequestedLevel != nil {
			t.Fatalf("expected nil RequestedLevel, got %v", panel.Sessions[0].RequestedLevel)
		}
	})
}
