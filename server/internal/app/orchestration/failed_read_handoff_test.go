package orchestration

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// #1728: a failed read decides no handoff either.
func TestHandoffRequestStopsOnAFailedRead(t *testing.T) {
	named := RequestHandoffInput{Tool: "claude-code", Model: "claude-sonnet-5-5", Reason: "switch model"}
	open := RequestHandoffInput{Level: "standard", Reason: "context full"}
	for _, tc := range []struct {
		name string
		in   RequestHandoffInput
		read string
	}{
		{"accounts", named, "accounts"},
		{"installations", named, "installations"},
		{"inventory choices", named, "inventory choices"},
		{"quotas", named, "quotas"},
		{"level overrides", named, "level overrides"},
		{"level model choices", named, "level choices"},
		{"arbitration: quotas", open, "quotas"},
		{"arbitration: open sessions", open, "open sessions"},
		{"arbitration: last launches", open, "last launches"},
		{"recent return", RequestHandoffInput{Reason: "context full", TriggerKind: domain.HandoffTriggerAuto}, "recent return"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := failedReadEnv()
			repo.fail = tc.read
			_, err := svc.RequestHandoff(context.Background(), failedReadOperator, 501, tc.in)
			assertUnavailable(t, err)
			if len(repo.handoffs) != 0 || len(repo.createdActions) != 0 {
				t.Fatalf("handed off despite the failed read: %+v %+v", repo.handoffs, repo.createdActions)
			}
		})
	}
}

// The stored setup of a handoff is no fallback for a failed read.
func TestPendingHandoffKeptOnAFailedRead(t *testing.T) {
	ctx := context.Background()
	params, _ := json.Marshal(map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5"})
	for name, launch := range map[string]func(*Service) error{
		"note deposit": func(s *Service) error {
			_, _, err := s.DepositHandoffNote(ctx, failedReadOperator, 501, "continue the work")
			return err
		},
		"expired rescue": func(s *Service) error {
			_, err := s.RescueExpiredHandoff(ctx, 7)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo := failedReadEnv()
			due := time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC)
			repo.handoffs = map[int64]domain.Handoff{501: {
				ID: 7, SessionID: 501, State: domain.HandoffStateNote, Parameters: params,
				TriggerKind: "manual", DueAt: &due,
			}}
			repo.fail = "quotas"
			stores := svc.stores
			stores.HandoffCore = &handoffByID{lot1aOrchRepo: repo.lot1aOrchRepo}
			svc.stores = stores
			assertUnavailable(t, launch(svc))
			if len(repo.createdActions) != 0 || repo.handoffs[501].State != domain.HandoffStateNote {
				t.Fatalf("launched despite the failed read: %+v %+v", repo.createdActions, repo.handoffs[501])
			}
		})
	}
}

type handoffByID struct{ *lot1aOrchRepo }

func (r *handoffByID) GetHandoffByID(_ context.Context, id int64) (domain.Handoff, error) {
	for _, h := range r.handoffs {
		if h.ID == id {
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

// The reads of the successor's account, of a wake-up and of the max guard.
func TestHandoffSetupReadsFail(t *testing.T) {
	ctx := context.Background()
	sess := domain.SessionDetail{
		Session:   domain.Session{ID: 501, AgentID: 11, Adapter: "claude-code"},
		MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
	}
	prep := preparedHandoff{Tool: "claude-code", Model: "claude-sonnet-5-5"}
	for _, read := range []string{"accounts", "installations", "find installation", "quotas"} {
		t.Run("successor account: "+read, func(t *testing.T) {
			svc, repo := failedReadEnv()
			repo.fail = read
			in := prep
			// Two accounts on the tool: the quotas tell them apart.
			repo.installations[0].Accounts = []domain.InstallationAccount{{ToolAccountID: 10}, {ToolAccountID: 11}}
			_, _, _, _, err := svc.handoffSpawnActionTarget(ctx, sess, in)
			assertUnavailable(t, err)
		})
	}
	for _, read := range []string{"level overrides", "level choices"} {
		t.Run("wake-up level: "+read, func(t *testing.T) {
			svc, repo := failedReadEnv()
			repo.fail = read
			_, err := svc.wakeLevelForHandoff(ctx, sess, "claude-code", "claude-sonnet-5-5", "", "")
			assertUnavailable(t, err)
		})
	}
	t.Run("max guard: installation", func(t *testing.T) {
		svc, repo := failedReadEnv()
		repo.fail = "find installation"
		agent := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 11, SessionID: 501}
		_, err := svc.checkHandoffMaxLevel(ctx, agent, sess, preparedHandoff{Tool: "claude-code"}, RequestHandoffInput{})
		if err == nil {
			t.Fatal("the max guard passed on a failed read")
		}
	})
}

// A retry chain does not take a failed read for "no candidate".
func TestLaunchChainRetryStopsOnAFailedRead(t *testing.T) {
	params := `{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","thread_id":101,"origin_thread_id":101,"choice":"odea"}`
	svc, repo, _ := chainEnv(t, params)
	reads := &failingReads{lot1aOrchRepo: &repo.lot1aOrchRepo, fail: "quotas"}
	stores := svc.stores
	stores.Quotas = reads
	svc.stores = stores
	conn := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "workstation"}
	_, err := svc.ReportTurnFailure(context.Background(), conn, TurnFailureInput{SessionKey: "key", Cause: "quota exhausted", Kind: "quota", FirstTurn: true})
	assertUnavailable(t, err)
	if len(repo.createdActions) != 0 {
		t.Fatalf("retried despite the failed read: %+v", repo.createdActions)
	}
}
