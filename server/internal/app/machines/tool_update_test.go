package machines

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type fakeToolUpdates struct {
	owner    int64
	openID   int64
	created  int
	raceLost bool
}

func (f *fakeToolUpdates) GetToolUpdateTarget(_ context.Context, machineID, ownerUserID int64, tool string) (machinesports.ToolUpdateTarget, error) {
	if ownerUserID != f.owner {
		return machinesports.ToolUpdateTarget{}, domain.ErrNotFound
	}
	seen := time.Unix(1000, 0)
	return machinesports.ToolUpdateTarget{
		MachineID: machineID, Machine: "host-a", InstallationID: 3, Tool: tool, Version: "1.0.0", AvailableVersion: "1.1.0",
		Capabilities: []byte(`{"present":{"odea/host.tool.update":{}}}`), LastActivityAt: &seen,
	}, nil
}

func (f *fakeToolUpdates) FindOpenToolUpdate(context.Context, int64) (int64, string, error) {
	if f.openID == 0 {
		return 0, "", domain.ErrNotFound
	}
	return f.openID, "in_progress", nil
}

func (f *fakeToolUpdates) CreateToolUpdateAction(context.Context, int64, string, []byte, time.Time) (int64, error) {
	if f.raceLost {
		f.openID = 9
		return 0, domain.ErrConflict
	}
	f.created++
	f.openID = 7
	return f.openID, nil
}

func TestRequestToolUpdate(t *testing.T) {
	t.Parallel()
	updates := &fakeToolUpdates{owner: 1}
	service := NewService(Stores{ToolUpdates: updates})
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	now := time.Unix(1001, 0)

	for range 2 {
		requested, err := service.RequestToolUpdate(context.Background(), owner, 2, "tool-a", now)
		if err != nil || requested.ActionID != 7 {
			t.Fatalf("requested = %+v, %v", requested, err)
		}
	}
	if updates.created != 1 {
		t.Fatalf("created %d actions, want 1", updates.created)
	}
	for name, actor := range map[string]domain.Actor{
		"another owner": {Kind: domain.ActorOperator, UserID: 2},
		"agent session": {Kind: domain.ActorSession, UserID: 1},
	} {
		var refusal *domain.Refusal
		if _, err := service.RequestToolUpdate(context.Background(), actor, 2, "tool-a", now); !errors.As(err, &refusal) {
			t.Errorf("%s: err = %v, want a refusal", name, err)
		}
	}

	raced := NewService(Stores{ToolUpdates: &fakeToolUpdates{owner: 1, raceLost: true}})
	requested, err := raced.RequestToolUpdate(context.Background(), owner, 2, "tool-a", now)
	if err != nil || requested.ActionID != 9 || requested.State != apiv3.ToolUpdateInProgressState {
		t.Fatalf("raced = %+v, %v", requested, err)
	}
}
