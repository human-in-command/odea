package machines

import (
	"context"
	"errors"
	"testing"
	"time"

	machinesports "odea/server/internal/ports/machines"
)

type adminDetailsRepo struct {
	tokens      []machinesports.AdminMachineTokenRow
	tokensErr   error
	merged      map[int64]string
	identities  []machinesports.AdminMachineIdentityRow
	identityErr error
	cutoff      time.Time
}

func (s *adminDetailsRepo) ListActiveMachineTokens(context.Context, []int64) ([]machinesports.AdminMachineTokenRow, error) {
	return s.tokens, s.tokensErr
}
func (s *adminDetailsRepo) ListMergedIntoNames(context.Context, []int64) (map[int64]string, error) {
	return s.merged, nil
}
func (s *adminDetailsRepo) ListMachineAgentIdentities(_ context.Context, _ []int64, cutoff time.Time) ([]machinesports.AdminMachineIdentityRow, error) {
	s.cutoff = cutoff
	return s.identities, s.identityErr
}

func TestGetAdminMachineDetailsIsBestEffort(t *testing.T) {
	cutoff := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	repo := &adminDetailsRepo{
		tokensErr:  errors.New("boom"),
		merged:     map[int64]string{3: "target"},
		identities: []machinesports.AdminMachineIdentityRow{{MachineID: 3, Name: "pi"}},
	}
	d := NewService(Stores{AdminDetails: repo}).GetAdminMachineDetails(context.Background(), []int64{3}, cutoff)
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
