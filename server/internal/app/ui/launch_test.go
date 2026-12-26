package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUILaunchRepo struct {
	choices       []uiports.LaunchInventoryChoice
	choicesErr    error
	accounts      []domain.ToolAccount
	suspendedErr  error
	installations []uiports.LaunchInstallationRow
	installErr    error
}

var _ uiports.UILaunchRepository = (*stubUILaunchRepo)(nil)

func (s *stubUILaunchRepo) ListLaunchInventoryChoices(context.Context, int64) ([]uiports.LaunchInventoryChoice, error) {
	return s.choices, s.choicesErr
}

func (s *stubUILaunchRepo) ListSuspensionMarks(context.Context, int64) ([]domain.ToolAccount, error) {
	return s.accounts, s.suspendedErr
}

func (s *stubUILaunchRepo) ListLaunchInstallations(context.Context, int64) ([]uiports.LaunchInstallationRow, error) {
	return s.installations, s.installErr
}
func (s *stubUILaunchRepo) ListLaunchMachines(context.Context, int64) ([]uiports.LaunchMachineRow, error) {
	return nil, nil
}
func (s *stubUILaunchRepo) UserHasAnyThread(context.Context, int64) (bool, error) {
	return false, nil
}

func TestGetLaunchOffersSnapshotEmptyInstallations(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	svc := NewService(Stores{Launch: &stubUILaunchRepo{}}, ports.NewFakeClock(now), "test")

	snap, err := svc.GetLaunchOffersSnapshot(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.Offers) != 0 {
		t.Fatalf("expected 0 offers, got %d", len(snap.Offers))
	}
}

func TestGetLaunchOffersSnapshotFiltersSuspendedProviders(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	v1 := "1.0.0"
	v2 := "2.0.0"
	v3 := "3.0.0"
	custom, openai := int64(2), int64(3)
	repo := &stubUILaunchRepo{
		accounts: []domain.ToolAccount{
			{ID: 1, Provider: "anthropic", Suspended: true},
			{ID: custom, Provider: "custom", Suspended: true},
			{ID: openai, Provider: "openai"},
		},
		installations: []uiports.LaunchInstallationRow{
			{
				Installation: domain.Installation{ID: 1, MachineID: 10, MachineName: "host-a", Tool: "claude"},
				Version:      &v1,
			},
			{
				Installation:    domain.Installation{ID: 2, MachineID: 10, MachineName: "host-a", Tool: "codex", ToolAccountID: &custom},
				Version:         &v2,
				AccountProvider: "custom",
			},
			{
				Installation:    domain.Installation{ID: 3, MachineID: 11, MachineName: "host-b", Tool: "codex", ToolAccountID: &openai},
				Version:         &v3,
				AccountProvider: "openai",
			},
		},
	}
	svc := NewService(Stores{Launch: repo}, ports.NewFakeClock(now), "test")

	snap, err := svc.GetLaunchOffersSnapshot(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.Offers) != 1 {
		t.Fatalf("expected 1 offer after filtering suspended providers, got %d", len(snap.Offers))
	}
	if snap.Offers[0].Installation.ID != 3 || snap.Offers[0].AccountProvider != "openai" {
		t.Fatalf("unexpected surviving offer: %+v", snap.Offers[0])
	}
	if snap.Offers[0].Version == nil || *snap.Offers[0].Version != v3 {
		t.Fatalf("expected version %q, got %v", v3, snap.Offers[0].Version)
	}
}

func TestGetLaunchOffersSnapshotBestEffortChoicesAndErrorPropagation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)

	t.Run("choices error is best-effort", func(t *testing.T) {
		t.Parallel()
		repo := &stubUILaunchRepo{
			choicesErr: errors.New("choices unavailable"),
			installations: []uiports.LaunchInstallationRow{
				{Installation: domain.Installation{ID: 42, MachineID: 2, MachineName: "node-1", Tool: "codex"}},
			},
		}
		svc := NewService(Stores{Launch: repo}, ports.NewFakeClock(now), "test")
		snap, err := svc.GetLaunchOffersSnapshot(context.Background(), 2)
		if err != nil {
			t.Fatalf("expected nil error on choices failure, got %v", err)
		}
		if len(snap.Choices) != 0 || len(snap.Offers) != 1 {
			t.Fatalf("unexpected snapshot: %+v", snap)
		}
	})

	t.Run("suspended error propagates", func(t *testing.T) {
		t.Parallel()
		repo := &stubUILaunchRepo{suspendedErr: errors.New("db down")}
		svc := NewService(Stores{Launch: repo}, ports.NewFakeClock(now), "test")
		if _, err := svc.GetLaunchOffersSnapshot(context.Background(), 2); err == nil {
			t.Fatal("expected error when suspended providers query fails")
		}
	})

	t.Run("installations error propagates", func(t *testing.T) {
		t.Parallel()
		repo := &stubUILaunchRepo{installErr: errors.New("db down")}
		svc := NewService(Stores{Launch: repo}, ports.NewFakeClock(now), "test")
		if _, err := svc.GetLaunchOffersSnapshot(context.Background(), 2); err == nil {
			t.Fatal("expected error when installations query fails")
		}
	})
}

// Two accounts of one provider: suspending one leaves the offers of the other.
func TestGetLaunchOffersSnapshotFiltersByAccount(t *testing.T) {
	t.Parallel()
	a, b := int64(1), int64(2)
	repo := &stubUILaunchRepo{
		accounts: []domain.ToolAccount{
			{ID: a, Provider: "openrouter", Suspended: true},
			{ID: b, Provider: "openrouter", Resumed: true},
		},
		installations: []uiports.LaunchInstallationRow{
			{Installation: domain.Installation{ID: 1, MachineID: 10, Tool: "dsh", ToolAccountID: &a}},
			{Installation: domain.Installation{ID: 2, MachineID: 10, Tool: "pi", ToolAccountID: &b}},
			{Installation: domain.Installation{ID: 3, MachineID: 10, Tool: "opencode", ToolAccountID: &a, Accounts: []domain.InstallationAccount{
				{ToolAccountID: a, Provider: "openrouter"}, {ToolAccountID: b, Provider: "openrouter"},
			}}},
		},
	}
	offered := func() map[int64]int {
		svc := NewService(Stores{Launch: repo}, ports.NewFakeClock(time.Date(2026, 12, 23, 7, 0, 0, 0, time.UTC)), "test")
		snap, err := svc.GetLaunchOffersSnapshot(context.Background(), 1)
		if err != nil {
			t.Fatalf("GetLaunchOffersSnapshot: %v", err)
		}
		out := make(map[int64]int)
		for _, o := range snap.Offers {
			out[o.Installation.ID] = len(o.Installation.Accounts)
		}
		return out
	}
	got := offered()
	if _, ok := got[2]; len(got) != 2 || !ok || got[3] != 1 {
		t.Fatalf("offers (installation: linked accounts) = %v, want 2 and 3 with one account", got)
	}
	repo.accounts[1].Resumed = false
	got = offered()
	if _, ok := got[2]; len(got) != 2 || !ok || got[3] != 1 {
		t.Fatalf("offers with unmarked sibling = %v, want 2 and 3 with one account", got)
	}
	repo.accounts[1].Suspended = true
	if got := offered(); len(got) != 0 {
		t.Fatalf("offers when both suspended = %v, want none", got)
	}
}
