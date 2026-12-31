package handoff

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type actionScopeRepo struct {
	*lot1aOrchRepo
	handoffsByID   map[int64]domain.Handoff
	handoffByOwner []domain.Handoff
}

func (r *actionScopeRepo) ListHandoffsByOwner(_ context.Context, ownerUserID int64, _ bool, _ int) ([]domain.Handoff, error) {
	var out []domain.Handoff
	for _, handoff := range r.handoffByOwner {
		if handoff.OwnerUserID != nil && *handoff.OwnerUserID == ownerUserID {
			out = append(out, handoff)
		}
	}
	return out, nil
}

func (r *actionScopeRepo) MarkHandoffSeen(_ context.Context, handoffID, ownerUserID int64, seenAt time.Time) (domain.Handoff, error) {
	handoff, ok := r.handoffsByID[handoffID]
	if !ok || handoff.OwnerUserID == nil || *handoff.OwnerUserID != ownerUserID {
		return domain.Handoff{}, domain.ErrNotFound
	}
	handoff.SeenAt = &seenAt
	return handoff, nil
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

func TestHandoffActionScopeRejectsNonOwnerPlatformAdmin(t *testing.T) {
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
		handoffs:      map[int64]domain.Handoff{200: {ID: 7, SessionID: 200, State: domain.HandoffStateNote, OwnerUserID: &ownerID}},
	}
	repo := &actionScopeRepo{
		lot1aOrchRepo:  base,
		handoffsByID:   map[int64]domain.Handoff{7: {ID: 7, SessionID: 200, OwnerUserID: &ownerID}},
		handoffByOwner: []domain.Handoff{{ID: 7, SessionID: 200, OwnerUserID: &ownerID}},
	}
	stores := lot1aStores(base)
	stores.HandoffCore = repo
	svc := newTestService(stubTxManager{}, stores, nil, sessRepo, &recordingEventBus{}, &stubClock{now: now})

	owner := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, UserLogin: "alice"}
	outsider := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "bob"}
	adminOutsider := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "bob-admin", PlatformAdmin: true}

	_, errOutHandoff := svc.RequestHandoff(ctx, outsider, 200, RequestHandoffInput{Reason: "relay", HandoffNote: "Continue."})
	_, errAdmHandoff := svc.RequestHandoff(ctx, adminOutsider, 200, RequestHandoffInput{Reason: "relay", HandoffNote: "Continue."})
	assertSameActionRefusal(t, "RequestHandoff", errAdmHandoff, errOutHandoff)

	_, _, errOutDep := svc.DepositHandoffNote(ctx, outsider, 200, "Continue.")
	_, _, errAdmDep := svc.DepositHandoffNote(ctx, adminOutsider, 200, "Continue.")
	assertSameActionRefusal(t, "DepositHandoffNote", errAdmDep, errOutDep)

	_, errOutSeen := svc.MarkHandoffSeen(ctx, outsider, 7)
	_, errAdmSeen := svc.MarkHandoffSeen(ctx, adminOutsider, 7)
	assertSameActionRefusal(t, "MarkHandoffSeen", errAdmSeen, errOutSeen)

	if hs, err := svc.ListUIHandoffs(ctx, adminOutsider, false, 10); err != nil || len(hs) != 0 {
		t.Fatalf("ListUIHandoffs(adminOutsider) = (%+v, %v), want empty", hs, err)
	}
	if hs, err := svc.ListUIHandoffs(ctx, owner, false, 10); err != nil || len(hs) != 1 {
		t.Fatalf("ListUIHandoffs(owner) = (%+v, %v), want 1 handoff", hs, err)
	}
}
