package app

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type stubBrowseRepo struct {
	ports.UIRepository
	machine    ports.UIBrowseMachine
	machineErr error
	inst       ports.UIBrowseInstallation
	instErr    error
}

func (s *stubBrowseRepo) GetBrowseMachine(context.Context, int64, string) (ports.UIBrowseMachine, error) {
	return s.machine, s.machineErr
}
func (s *stubBrowseRepo) FindBrowseInstallation(context.Context, int64, string) (ports.UIBrowseInstallation, error) {
	return s.inst, s.instErr
}

func TestFindBrowseTarget(t *testing.T) {
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	svc := func(r *stubBrowseRepo) *UIService {
		return NewUIService(r, ports.NewFakeClock(time.Unix(0, 0)), "test")
	}
	ctx := context.Background()

	got, err := svc(&stubBrowseRepo{
		machine: ports.UIBrowseMachine{ID: 3, CapabilitiesRaw: []byte(`{}`)},
		inst:    ports.UIBrowseInstallation{ID: 9, Tool: "claude-code"},
	}).FindBrowseTarget(ctx, actor, "box", "")
	if err != nil || got.Machine.ID != 3 || got.Installation.ID != 9 || got.Installation.Tool != "claude-code" {
		t.Fatalf("found target = %+v, %v", got, err)
	}

	_, err = svc(&stubBrowseRepo{machineErr: domain.ErrNotFound}).FindBrowseTarget(ctx, actor, "box", "")
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Status != http.StatusNotFound {
		t.Fatalf("unknown machine error = %v, want a 404 refusal", err)
	}

	_, err = svc(&stubBrowseRepo{machine: ports.UIBrowseMachine{ID: 3}, instErr: domain.ErrNotFound}).FindBrowseTarget(ctx, actor, "box", "pi")
	if !errors.As(err, &refusal) || refusal.Status != http.StatusConflict {
		t.Fatalf("no installation error = %v, want a 409 refusal", err)
	}

	boom := errors.New("boom")
	if _, err = svc(&stubBrowseRepo{machineErr: boom}).FindBrowseTarget(ctx, actor, "box", ""); !errors.Is(err, boom) {
		t.Fatalf("read error = %v, want it passed through", err)
	}

	if _, err = svc(&stubBrowseRepo{}).FindBrowseTarget(ctx, domain.Actor{}, "box", ""); err == nil {
		t.Fatal("unauthenticated actor accepted")
	}
}
