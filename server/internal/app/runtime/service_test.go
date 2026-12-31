package runtime

import (
	"context"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// A store belongs here only if a running session needs it (#1828).
func TestServiceIsBuiltOnFewStores(t *testing.T) {
	t.Parallel()
	if count := reflect.TypeFor[Stores]().NumField(); count >= 15 {
		t.Fatalf("runtime.Stores has %d stores, want fewer than 15", count)
	}

	now := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	rec := &auditRecorder{request: domain.PermissionRequest{
		RequestID: "req-1", SessionID: 7, MachineID: 5, State: "open", ExpiresOn: now.Add(-time.Minute),
	}}
	svc := NewService(stubTxManager{}, Stores{Permissions: rec}, stubSessions{7: {OwnerUserID: 1}}, nil,
		&recordingEventBus{}, &stubClock{now: now}, quietNeighbours{}, quietNeighbours{})

	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 5}
	if _, err := svc.WaitPermissionAnswer(context.Background(), machine, "req-1", 0); err != nil {
		t.Fatalf("WaitPermissionAnswer: %v", err)
	}
	if len(rec.details) != 1 {
		t.Fatalf("audit lines = %v, want the expired request closed once", rec.details)
	}
}
