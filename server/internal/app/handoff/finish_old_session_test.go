package handoff

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type gentleEndPresence struct {
	livenessStore
	inTurn bool
}

func (p gentleEndPresence) GetPresence(context.Context, int64) (*ports.SessionPresence, error) {
	flag := p.inTurn
	return &ports.SessionPresence{InTurn: &flag}, nil
}

type pendingEndTestRepo struct {
	*lot1aOrchRepo
	spawn       *domain.Action
	pending     domain.Handoff
	hasPending  bool
	endModes    []string
	pendingSets []time.Time
	breadcrumbs []string
}

func (r *pendingEndTestRepo) GetSessionLastSpawnAction(context.Context, int64) (*domain.Action, error) {
	return r.spawn, nil
}

func (r *pendingEndTestRepo) GetSessionHandoffMetadata(context.Context, int64) (string, string, *int64, error) {
	return "", "", nil, nil
}

func (r *pendingEndTestRepo) GetPendingEndHandoffsBySessions(_ context.Context, sessionIDs []int64) (map[int64]domain.Handoff, error) {
	out := make(map[int64]domain.Handoff)
	if !r.hasPending {
		return out, nil
	}
	for _, sid := range sessionIDs {
		if sid == r.pending.SessionID {
			out[sid] = r.pending
		}
	}
	return out, nil
}

func (r *pendingEndTestRepo) TakePendingHandoffEnd(context.Context, int64) (bool, error) {
	if !r.hasPending {
		return false, nil
	}
	r.hasPending = false
	return true, nil
}

func (r *pendingEndTestRepo) SetHandoffEnd(_ context.Context, _ int64, endMode string, _ *int64) error {
	r.endModes = append(r.endModes, endMode)
	return nil
}

func (r *pendingEndTestRepo) SetHandoffPendingEnd(_ context.Context, _ int64, since time.Time) error {
	r.pendingSets = append(r.pendingSets, since)
	return nil
}

func (r *pendingEndTestRepo) InsertSessionBreadcrumb(_ context.Context, _ int64, _ *int64, _, line string, _ time.Time) (int64, error) {
	r.breadcrumbs = append(r.breadcrumbs, line)
	return int64(len(r.breadcrumbs)), nil
}

func TestFinishHandoffIfIdleEnforcesFiveMinuteCap(t *testing.T) {
	ctx := context.Background()
	waitSince := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	clk := &stubClock{now: waitSince.Add(4*time.Minute + 59*time.Second)}
	oldSess := domain.SessionDetail{
		Session:   domain.Session{ID: 103, AgentID: 7, Code: "old01", SessionKey: "k103", Adapter: "opencode"},
		MachineID: 5,
	}
	repo := &pendingEndTestRepo{
		lot1aOrchRepo: &lot1aOrchRepo{},
		spawn:         &domain.Action{ID: 55},
		hasPending:    true,
		pending: domain.Handoff{
			ID:              9,
			SessionID:       oldSess.ID,
			AgentID:         oldSess.AgentID,
			State:           domain.HandoffStateDone,
			WaitEndsAt:      &waitSince,
			RequesterKind:   "operator",
			RequesterHandle: "Odea",
		},
	}
	stores := lot1aStores(repo.lot1aOrchRepo)
	stores.Handoffs = repo
	stores.HandoffInventory = repo
	stores.HandoffReturns = repo
	stores.HandoffRelay = repo
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{oldSess.ID: oldSess}}
	svc := newTestService(stubTxManager{}, stores, nil, sessions, &recordingEventBus{}, clk)
	svc.SetEphemeralStore(gentleEndPresence{inTurn: true})

	done, err := svc.FinishHandoffsIfIdle(ctx, []int64{oldSess.ID})
	if err != nil || done != 0 || len(repo.createdActions) != 0 {
		t.Fatalf("at 4m59s: done=%d actions=%d err=%v, want 0/0/nil", done, len(repo.createdActions), err)
	}

	clk.now = waitSince.Add(5 * time.Minute)
	done, err = svc.FinishHandoffsIfIdle(ctx, []int64{oldSess.ID})
	if err != nil || done != 1 {
		t.Fatalf("at 5m00s: done=%d err=%v, want 1/nil", done, err)
	}
	if len(repo.createdActions) != 1 || repo.createdActions[0].Type != domain.ActionTypeSessionTerminate {
		t.Fatalf("expected 1 terminate action, got %+v", repo.createdActions)
	}
	if len(repo.endModes) != 1 || repo.endModes[0] != domain.HandoffEndTerminated {
		t.Fatalf("endModes = %v, want [%s]", repo.endModes, domain.HandoffEndTerminated)
	}
}

func TestFinishOldSessionExternalMarkedWithoutTerminate(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	repo := &pendingEndTestRepo{lot1aOrchRepo: &lot1aOrchRepo{}}
	stores := lot1aStores(repo.lot1aOrchRepo)
	stores.Handoffs = repo
	stores.HandoffInventory = repo
	stores.HandoffRelay = repo
	svc := newTestService(stubTxManager{}, stores, nil, nil, &recordingEventBus{}, &stubClock{now: now})
	svc.SetEphemeralStore(gentleEndPresence{inTurn: true})
	oldSess := domain.SessionDetail{
		Session:   domain.Session{ID: 104, AgentID: 7, Code: "ext01", Adapter: "claude-code"},
		MachineID: 5,
	}

	svc.finishOldSession(ctx, domain.Handoff{ID: 10}, oldSess, oldSessionEnd{}, "dev@host#succ", true, now)

	if len(repo.createdActions) != 0 {
		t.Fatalf("external session must not be terminated, got %+v", repo.createdActions)
	}
	if len(repo.endModes) != 1 || repo.endModes[0] != domain.HandoffEndMarked {
		t.Fatalf("endModes = %v, want [%s]", repo.endModes, domain.HandoffEndMarked)
	}
	if len(repo.breadcrumbs) != 1 {
		t.Fatalf("expected 1 relayed breadcrumb, got %d", len(repo.breadcrumbs))
	}
}
