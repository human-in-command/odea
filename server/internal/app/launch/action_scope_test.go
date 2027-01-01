package launch

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	launchports "odea/server/internal/ports/launch"
)

type actionScopeOrchRepo struct {
	*preDeclLaunchOrchRepo
	repoInfo domain.SessionRepositoryInfo
}

func (r *actionScopeOrchRepo) GetSessionRepositoryInfo(context.Context, int64) (domain.SessionRepositoryInfo, error) {
	return r.repoInfo, nil
}

func (r *actionScopeOrchRepo) GetRepositoryEndContext(context.Context, int64, string) (domain.RepositoryEndContext, error) {
	return domain.RepositoryEndContext{}, nil
}

func (r *actionScopeOrchRepo) MarkSessionEndPrompted(context.Context, int64, time.Time) (bool, error) {
	return true, nil
}

func assertSameActionRefusal(t *testing.T, label string, errAdmin, errOutsider error) {
	t.Helper()
	var refAdmin, refOutsider *domain.Refusal
	if !errors.As(errAdmin, &refAdmin) || !errors.As(errOutsider, &refOutsider) {
		t.Fatalf("%s: expected *domain.Refusal for both, got admin=%v outsider=%v", label, errAdmin, errOutsider)
	}
	if refAdmin.HTTPStatus() != refOutsider.HTTPStatus() || refAdmin.Code != refOutsider.Code {
		t.Fatalf("%s: admin refusal (%d %s) differed from outsider (%d %s)",
			label, refAdmin.HTTPStatus(), refAdmin.Code, refOutsider.HTTPStatus(), refOutsider.Code)
	}
}

func TestSessionActionScopeRejectsNonOwnerPlatformAdmin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	ownerID := int64(1)

	sessRepo := &lot1aSessionRepo{
		sessions: map[int64]domain.SessionDetail{
			200: {
				Session:     domain.Session{ID: 200, AgentID: 2, Code: "wrk01", Adapter: "claude-code", LastSeenAt: now},
				AgentName:   "worker",
				AgentType:   "claude-code",
				MachineID:   10,
				MachineName: "devbox",
				OwnerUserID: ownerID,
			},
		},
	}
	base := &lot1aOrchRepo{
		installations: []domain.Installation{{ID: 1, MachineID: 10, Tool: "claude-code"}},
		termStates:    map[int64]domain.SessionTerminationState{200: {LastSeenAt: now}},
	}
	repo := &actionScopeOrchRepo{
		preDeclLaunchOrchRepo: &preDeclLaunchOrchRepo{
			lot1aOrchRepo: base,
			ownerMachID:   10,
			ownerUserID:   ownerID,
			actions: map[int64]domain.Action{
				701: {ID: 701, Type: domain.ActionTypeSessionSpawn, State: domain.ActionStateRequested, Parameters: []byte(`{"machine_id":10,"tool":"claude-code"}`)},
			},
		},
		repoInfo: domain.SessionRepositoryInfo{MachineID: 10, OwnerUserID: ownerID},
	}
	stores := lot1aStores(base)
	stores.Actions = repo
	stores.ConnectorConfig = repo
	svc := newTestService(stubTxManager{}, stores, lot1aAccountStores(base), nil, sessRepo, nil, &recordingEventBus{}, &stubClock{now: now})

	owner := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, UserLogin: "alice"}
	outsider := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "bob"}
	adminOutsider := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "bob-admin", PlatformAdmin: true}

	_, errOutStop := svc.TerminateSession(ctx, outsider, 200, "nope")
	_, errAdmStop := svc.TerminateSession(ctx, adminOutsider, 200, "nope")
	assertSameActionRefusal(t, "TerminateSession", errAdmStop, errOutStop)

	_, _, errOutCancel := svc.TerminateLaunchAction(ctx, outsider, 701, "nope")
	_, _, errAdmCancel := svc.TerminateLaunchAction(ctx, adminOutsider, 701, "nope")
	assertSameActionRefusal(t, "TerminateLaunchAction", errAdmCancel, errOutCancel)

	_, errOutEffort := svc.SetSessionEffort(ctx, outsider, 200, "low", 0)
	_, errAdmEffort := svc.SetSessionEffort(ctx, adminOutsider, 200, "low", 0)
	assertSameActionRefusal(t, "SetSessionEffort", errAdmEffort, errOutEffort)

	_, errOutEndCheck := svc.RepositoryEndCheck(ctx, outsider, 200, RepositoryEndCheckInput{})
	_, errAdmEndCheck := svc.RepositoryEndCheck(ctx, adminOutsider, 200, RepositoryEndCheckInput{})
	assertSameActionRefusal(t, "RepositoryEndCheck", errAdmEndCheck, errOutEndCheck)

	if _, err := svc.SetSessionEffort(ctx, owner, 200, "low", 0); err != nil {
		t.Fatalf("owner SetSessionEffort failed: %v", err)
	}
	if _, err := svc.TerminateSession(ctx, owner, 200, "done"); err != nil {
		t.Fatalf("owner TerminateSession failed: %v", err)
	}
}

type stubRoutingRepo struct {
	gotOwner int64
}

func (r *stubRoutingRepo) ListSessionPathCandidates(_ context.Context, ownerUserID int64, _, _ string) ([]launchports.SessionPathCandidateRow, error) {
	r.gotOwner = ownerUserID
	return nil, nil
}
func (r *stubRoutingRepo) UpdateMachineDeclaration(context.Context, int64, []byte, []byte) error {
	return nil
}
func (r *stubRoutingRepo) GetThreadSubject(context.Context, int64) (string, error) {
	return "", nil
}

func TestListSessionPathCandidatesUsesCallerOwnerOnly(t *testing.T) {
	t.Parallel()
	routing := &stubRoutingRepo{}
	svc := newTestService(stubTxManager{}, Stores{Routing: routing}, toolaccounts.Stores{}, nil, nil, nil, nil, &stubClock{now: time.Now().UTC()})
	if _, err := svc.ListSessionPathCandidates(context.Background(), 42, "abc12", ""); err != nil {
		t.Fatalf("ListSessionPathCandidates: %v", err)
	}
	if routing.gotOwner != 42 {
		t.Fatalf("gotOwner = %d, want 42", routing.gotOwner)
	}
}
