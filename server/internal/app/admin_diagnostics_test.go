package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/ports"
)

type adminDetailsRepo struct {
	ports.MachineRepository
	tokens      []ports.AdminMachineTokenRow
	tokensErr   error
	merged      map[int64]string
	identities  []ports.AdminMachineIdentityRow
	identityErr error
	cutoff      time.Time
}

func (s *adminDetailsRepo) ListActiveMachineTokens(context.Context, []int64) ([]ports.AdminMachineTokenRow, error) {
	return s.tokens, s.tokensErr
}
func (s *adminDetailsRepo) ListMergedIntoNames(context.Context, []int64) (map[int64]string, error) {
	return s.merged, nil
}
func (s *adminDetailsRepo) ListMachineAgentIdentities(_ context.Context, _ []int64, cutoff time.Time) ([]ports.AdminMachineIdentityRow, error) {
	s.cutoff = cutoff
	return s.identities, s.identityErr
}

func TestGetAdminMachineDetailsIsBestEffort(t *testing.T) {
	cutoff := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	repo := &adminDetailsRepo{
		tokensErr:  errors.New("boom"),
		merged:     map[int64]string{3: "target"},
		identities: []ports.AdminMachineIdentityRow{{MachineID: 3, Name: "pi"}},
	}
	d := NewMachineService(repo).GetAdminMachineDetails(context.Background(), []int64{3}, cutoff)
	if len(d.Tokens) != 0 {
		t.Fatalf("tokens = %v, want none after a read error", d.Tokens)
	}
	if d.MergedInto[3] != "target" || len(d.Identities) != 1 || d.Identities[0].Name != "pi" {
		t.Fatalf("details = %+v, want the readable parts kept", d)
	}
	if !repo.cutoff.Equal(cutoff) {
		t.Fatalf("pulse cutoff = %v, want %v", repo.cutoff, cutoff)
	}
}
