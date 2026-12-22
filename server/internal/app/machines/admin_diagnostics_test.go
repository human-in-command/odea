package machines

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type adminDetailsRepo struct {
	tokens      []machinesports.AdminMachineTokenRow
	tokensErr   error
	merged      map[int64]string
	mergedErr   error
	identities  []machinesports.AdminMachineIdentityRow
	identityErr error
	cutoff      time.Time
}

func (s *adminDetailsRepo) ListActiveMachineTokens(context.Context, []int64) ([]machinesports.AdminMachineTokenRow, error) {
	return s.tokens, s.tokensErr
}
func (s *adminDetailsRepo) ListMergedIntoNames(context.Context, []int64) (map[int64]string, error) {
	return s.merged, s.mergedErr
}
func (s *adminDetailsRepo) ListMachineAgentIdentities(_ context.Context, _ []int64, cutoff time.Time) ([]machinesports.AdminMachineIdentityRow, error) {
	s.cutoff = cutoff
	return s.identities, s.identityErr
}

func TestGetAdminMachineDetailsNamesTheUnreadPart(t *testing.T) {
	boom := errors.New("boom")
	cutoff := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		part apiv3.UnreadPart
		fail func(*adminDetailsRepo)
	}{
		{apiv3.UnreadPartMachineTokens, func(r *adminDetailsRepo) { r.tokensErr = boom }},
		{apiv3.UnreadPartMergeTargets, func(r *adminDetailsRepo) { r.mergedErr = boom }},
		{apiv3.UnreadPartAgentIdentities, func(r *adminDetailsRepo) { r.identityErr = boom }},
	}
	for _, tc := range cases {
		t.Run(string(tc.part), func(t *testing.T) {
			repo := &adminDetailsRepo{
				tokens:     []machinesports.AdminMachineTokenRow{{MachineID: 3}},
				merged:     map[int64]string{3: "target"},
				identities: []machinesports.AdminMachineIdentityRow{{MachineID: 3, Name: "pi"}},
			}
			tc.fail(repo)
			d := NewService(Stores{AdminDetails: repo}).GetAdminMachineDetails(context.Background(), []int64{3}, cutoff)
			if want := []apiv3.UnreadPart{tc.part}; !slices.Equal(d.Unread, want) {
				t.Fatalf("unread = %v, want %v", d.Unread, want)
			}
			if got := len(d.Tokens) + len(d.MergedInto) + len(d.Identities); got != 2 {
				t.Fatalf("details = %+v, want the readable parts kept", d)
			}
			if !repo.cutoff.Equal(cutoff) {
				t.Fatalf("pulse cutoff = %v, want %v", repo.cutoff, cutoff)
			}
		})
	}
	healthy := NewService(Stores{AdminDetails: &adminDetailsRepo{}}).GetAdminMachineDetails(context.Background(), []int64{3}, cutoff)
	if healthy.Unread != nil {
		t.Fatalf("healthy reads must name no part, got %v", healthy.Unread)
	}
}
