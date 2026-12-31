package handoff

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestFinishOldSessionWritesHandoffEndReason(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	originThreadID := int64(42)
	repo := &levelChainRepo{lot1aOrchRepo: &lot1aOrchRepo{}, spawn: &domain.Action{ID: 5, OriginThreadID: &originThreadID}}
	stores := lot1aStores(repo.lot1aOrchRepo)
	stores.HandoffInventory = repo
	svc := newTestService(stubTxManager{}, stores, nil, nil, &recordingEventBus{}, &stubClock{now: now})
	old := domain.SessionDetail{
		Session:   domain.Session{ID: 103, Code: "c103", SessionKey: "k103", Adapter: "gemini"},
		MachineID: 5,
	}
	end, err := svc.readOldSessionEnd(ctx, old)
	if err != nil {
		t.Fatal(err)
	}
	svc.finishOldSession(ctx, domain.Handoff{ID: 9, RequesterKind: "operator", RequesterHandle: "Odea"}, old, end, "succ", false, now)
	if len(repo.createdActions) != 1 {
		t.Fatalf("created = %d, want 1", len(repo.createdActions))
	}
	var params map[string]any
	if err := json.Unmarshal(repo.createdActions[0].Parameters, &params); err != nil {
		t.Fatalf("unmarshal parameters: %v", err)
	}
	if want := apiv3.SessionEndHandoff; params["end_reason"] != string(want) {
		t.Fatalf("action end_reason = %v, want %q", params["end_reason"], want)
	}
	created := repo.createdActions[0]
	if created.ParentActionID == nil || *created.ParentActionID != 5 ||
		created.OriginThreadID == nil || *created.OriginThreadID != originThreadID {
		t.Fatalf("action parent/origin = %+v", created)
	}
}
