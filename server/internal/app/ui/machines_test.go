package ui

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIMachinesRepo struct {
	uiports.MachineActionsRepository
	lookup    uiports.UIInstallMachineLookup
	lookupErr error
	createdBy string
	weightErr error
	noteErr   error
	roleErr   error
	ownedMach domain.Machine
	ownedErr  error
}

func (s *stubUIMachinesRepo) LookupMachineForInstallCode(context.Context, int64, string) (uiports.UIInstallMachineLookup, error) {
	return s.lookup, s.lookupErr
}
func (s *stubUIMachinesRepo) CreateInstallationCode(_ context.Context, _ int64, _ string, _ *int64, _ time.Time, createdBy string, _ time.Time) error {
	s.createdBy = createdBy
	return nil
}
func (s *stubUIMachinesRepo) GetOwnedMachine(context.Context, int64, int64) (domain.Machine, error) {
	return s.ownedMach, s.ownedErr
}
func (s *stubUIMachinesRepo) ListActiveOwnedMachineIDs(context.Context, int64) ([]int64, error) {
	return []int64{1, 2}, nil
}
func (s *stubUIMachinesRepo) SetToolAccountLaunchWeight(context.Context, int64, int64, domain.LaunchWeight, time.Time) (string, error) {
	if s.weightErr != nil {
		return "", s.weightErr
	}
	return "anthropic", nil
}
func (s *stubUIMachinesRepo) EnsureReconnectTable(context.Context) error { return nil }
func (s *stubUIMachinesRepo) ListUIReconnects(context.Context, int64) ([]uiports.UIReconnectRow, error) {
	return []uiports.UIReconnectRow{{ID: "r1", Tool: "codex"}}, nil
}
func (s *stubUIMachinesRepo) ListOwnedHandoffIDs(context.Context, []int64, int64) (map[int64]bool, error) {
	return map[int64]bool{9: true}, nil
}
func (s *stubUIMachinesRepo) GetUIHandoffNote(context.Context, int64, int64) (uiports.UIHandoffNoteRow, error) {
	if s.noteErr != nil {
		return uiports.UIHandoffNoteRow{}, s.noteErr
	}
	return uiports.UIHandoffNoteRow{SessionID: 3, State: domain.HandoffStateNote}, nil
}
func (s *stubUIMachinesRepo) UpdateUISessionRole(context.Context, int64, int64, string) (string, error) {
	if s.roleErr != nil {
		return "", s.roleErr
	}
	return "abc12", nil
}
func (s *stubUIMachinesRepo) EnsureHumanAgent(context.Context, int64, string) (int64, string, error) {
	return 7, "alice@agora", nil
}

func TestUIMachinesAndSessions(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubUIMachinesRepo{
		lookup:    uiports.UIInstallMachineLookup{ID: 42, IsOperator: true, Return: domain.MachineReturn{Name: "op"}},
		weightErr: domain.ErrNotFound,
		noteErr:   domain.ErrNotFound,
		roleErr:   domain.ErrNotFound,
		ownedErr:  domain.ErrNotFound,
	}
	svc := NewService(Stores{Machines: repo, SessionMeta: repo, MachineActions: repo}, ports.NewFakeClock(now), "test")
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: ""}

	if id, err := svc.LookupInstallCodeMachine(context.Background(), alice, "  "); err != nil || id != nil {
		t.Fatalf("empty machine should return nil, nil: id=%v err=%v", id, err)
	}
	if _, err := svc.LookupInstallCodeMachine(context.Background(), alice, "op"); err == nil {
		t.Fatal("expected operator machine refusal")
	}
	repo.lookup = uiports.UIInstallMachineLookup{ID: 42, Return: domain.MachineReturn{Name: "box"}}
	if id, err := svc.LookupInstallCodeMachine(context.Background(), alice, "box"); err != nil || id == nil || *id != 42 {
		t.Fatalf("expected machine 42, got %v err=%v", id, err)
	}
	if err := svc.CreateInstallationCode(context.Background(), alice, "hash", nil, now, now.Add(time.Minute)); err != nil || repo.createdBy != "operator" {
		t.Fatalf("expected fallback createdBy=operator, got %q err=%v", repo.createdBy, err)
	}

	if _, err := svc.GetOwnedMachine(context.Background(), alice, 99); err == nil {
		t.Fatal("expected not found for missing machine")
	} else {
		var r *domain.Refusal
		if !errors.As(err, &r) || r.HTTPStatus() != http.StatusNotFound {
			t.Fatalf("unexpected refusal: %v", err)
		}
	}

	if _, _, err := svc.SetToolAccountLaunchWeight(context.Background(), alice, 5, "invalid"); err == nil {
		t.Fatal("expected invalid weight refusal")
	}
	if _, _, err := svc.SetToolAccountLaunchWeight(context.Background(), alice, 5, "normal"); err == nil {
		t.Fatal("expected not found weight refusal")
	}
	repo.weightErr = nil
	if prov, w, err := svc.SetToolAccountLaunchWeight(context.Background(), alice, 5, "normal"); err != nil || prov != "anthropic" || w == "" {
		t.Fatalf("SetToolAccountLaunchWeight: prov=%q w=%q err=%v", prov, w, err)
	}

	if _, err := svc.GetUIHandoffNote(context.Background(), alice, 8); err == nil {
		t.Fatal("expected not found handoff note")
	}
	if _, _, err := svc.SetUISessionRole(context.Background(), alice, 8, "bad\nrole"); err == nil {
		t.Fatal("expected invalid multiline role")
	}
	if _, _, err := svc.SetUISessionRole(context.Background(), alice, 8, "reviewer"); err == nil {
		t.Fatal("expected not found session role")
	}
	repo.roleErr = nil
	if code, role, err := svc.SetUISessionRole(context.Background(), alice, 8, "  reviewer  "); err != nil || code != "abc12" || role != "reviewer" {
		t.Fatalf("SetUISessionRole: code=%q role=%q err=%v", code, role, err)
	}
	if own, err := svc.ListOwnedHandoffIDs(context.Background(), 0, []int64{9}); err != nil || len(own) != 0 {
		t.Fatalf("expected empty map for userID=0, got %v err=%v", own, err)
	}
	if id, handle, err := svc.EnsureHumanAgent(context.Background(), alice); err != nil || id != 7 || handle != "alice@agora" {
		t.Fatalf("EnsureHumanAgent: id=%d handle=%q err=%v", id, handle, err)
	}
}
