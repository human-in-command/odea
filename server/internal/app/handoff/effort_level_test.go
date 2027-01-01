package handoff

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type effortLevelRepo struct {
	*lot1aOrchRepo
	model, reasoning string
	approval         domain.LaunchApproval
	spent            []string
}

func (r *effortLevelRepo) GetLaunchApproval(context.Context, int64, int64, *int64) (domain.LaunchApproval, error) {
	out := r.approval
	out.AlreadyUsed = len(r.spent) > 0
	return out, nil
}

func (r *effortLevelRepo) ConsumeLaunchApproval(_ context.Context, _ int64, purpose string, _, _, _, _ *int64, _ time.Time) (bool, error) {
	r.spent = append(r.spent, purpose)
	return true, nil
}

func (r *effortLevelRepo) GetSessionLastSpawnAction(context.Context, int64) (*domain.Action, error) {
	return nil, nil
}

func (r *effortLevelRepo) GetSessionHandoffMetadata(context.Context, int64) (string, string, *int64, error) {
	return r.model, r.reasoning, nil, nil
}

func newEffortLevelService(t *testing.T) (*Service, *effortLevelRepo) {
	t.Helper()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	if _, ok := domain.EffortVariantRank("claude-code", "claude-haiku-5-5", "high", nil, nil); !ok {
		t.Fatal("the grid lost its effort variant")
	}
	repo := &effortLevelRepo{
		lot1aOrchRepo: &lot1aOrchRepo{levelChoices: []domain.LevelModelChoice{
			{Tool: "claude-code", Provider: "anthropic", LevelRank: domain.MaxRank, ModelID: "claude-haiku-5-5-high"},
		}},
		model: "claude-haiku-5-5", reasoning: "low",
		approval: domain.LaunchApproval{
			MessageID: 900, Found: true, Kind: domain.MessageKindMessage, AuthorIsHuman: true, AuthorUserID: 1,
			CreatedAt: now.Add(-time.Hour), LauncherIsParticipant: true, LauncherJoinedBefore: true,
		},
	}
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{501: {
		Session:   domain.Session{ID: 501, AgentID: 11, Adapter: "claude-code", LastSeenAt: now},
		AgentName: "Alice", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
	}}}
	stores := lot1aStores(repo.lot1aOrchRepo)
	stores.HandoffInventory = repo
	stores.launches.LaunchApprovals = repo
	return newTestService(stubTxManager{}, stores, nil, sessions, &recordingEventBus{}, &stubClock{now: now}), repo
}

func TestEffortChangeAppliesTheLevelRule(t *testing.T) {
	ctx := context.Background()
	self := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 11, SessionID: 501, MachineID: 10}
	svc, repo := newEffortLevelService(t)
	_, err := svc.launches.SetSessionEffort(ctx, self, 501, "high", 0)
	assertRefusal(t, err, 409, domain.CodeHumanApprovalRequired)
	if len(repo.createdActions) != 0 {
		t.Fatalf("a refused effort left actions: %+v", repo.createdActions)
	}
}

func TestEffortChangeSpendsTheApprovalOnce(t *testing.T) {
	ctx := context.Background()
	self := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 11, SessionID: 501, MachineID: 10}
	svc, repo := newEffortLevelService(t)
	if _, err := svc.launches.SetSessionEffort(ctx, self, 501, "high", 900); err != nil {
		t.Fatalf("an approved effort: %v", err)
	}
	if len(repo.spent) != 1 || repo.spent[0] != "effort" || len(repo.createdActions) != 1 {
		t.Fatalf("spent %v, actions %d", repo.spent, len(repo.createdActions))
	}
	_, err := svc.launches.SetSessionEffort(ctx, self, 501, "high", 900)
	assertRefusal(t, err, 409, domain.ApprovalAlreadyUsed(900).Code)
}

func TestEffortChangeLeavesTheRestAlone(t *testing.T) {
	ctx := context.Background()
	self := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 11, SessionID: 501, MachineID: 10}
	for _, tc := range []struct {
		name          string
		actor         domain.Actor
		current, next string
	}{
		{"an ordinary effort", self, "medium", "low"},
		{"a session already at max", self, "high", "high"},
		{"a person", domain.Actor{Kind: domain.ActorOperator, UserID: 1}, "low", "high"},
	} {
		svc, repo := newEffortLevelService(t)
		repo.reasoning = tc.current
		if _, err := svc.launches.SetSessionEffort(ctx, tc.actor, 501, tc.next, 900); err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
		if len(repo.spent) != 0 {
			t.Errorf("%s spent an approval: %v", tc.name, repo.spent)
		}
	}
}

func TestMachineTokenCannotRaiseAnEffortToMax(t *testing.T) {
	ctx := context.Background()
	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}
	svc, repo := newEffortLevelService(t)
	_, err := svc.launches.SetSessionEffort(ctx, machine, 501, "high", 0)
	assertRefusal(t, err, 409, domain.CodeHumanApprovalRequired)
	repo.approval = domain.LaunchApproval{MessageID: 900}
	_, err = svc.launches.SetSessionEffort(ctx, machine, 501, "high", 900)
	assertRefusal(t, err, 404, domain.CodeApprovalNotFound)
	if len(repo.createdActions) != 0 || len(repo.spent) != 0 {
		t.Fatalf("a refused effort left actions %+v, spent %v", repo.createdActions, repo.spent)
	}
}
