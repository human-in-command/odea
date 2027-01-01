package machines

import (
	"context"
	"errors"
	"slices"
	"testing"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type namedRulesError struct{ part apiv3.UnreadPart }

func (e namedRulesError) Error() string                { return "launch rules read failed" }
func (e namedRulesError) UnreadPart() apiv3.UnreadPart { return e.part }

func TestLaunchRulesFailureNamesItsPart(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want apiv3.UnreadPart
	}{
		{"a failed project index names project_index", namedRulesError{apiv3.UnreadPartProjectIndex}, apiv3.UnreadPartProjectIndex},
		{"a failed read with no part names installations", errors.New("boom"), apiv3.UnreadPartInstallations},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &machineOverviewFakeRepo{machines: []machinesports.OverviewMachineRow{{ID: 10, Name: "devbox", OwnerUserID: 1}}}
			svc := NewService(Stores{Overview: repo, OverviewInventory: repo, OverviewAccounts: repo})
			svc.SetLaunchRules(func(context.Context, int64) (domain.OwnerLaunchRules, error) {
				return domain.OwnerLaunchRules{}, tc.err
			})
			snap, err := svc.GetMachinesOverviewSnapshot(context.Background(), 1)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if rules, listed := snap.LaunchRules[1]; !listed || rules != nil {
				t.Fatalf("launch rules = %v (listed %v), want a listed failed owner", rules, listed)
			}
			if got := snap.DetailsByMachine[10].Unread; !slices.Equal(got, []apiv3.UnreadPart{tc.want}) {
				t.Fatalf("machine unread = %v, want [%s]", got, tc.want)
			}
			if len(snap.Unread) != 0 {
				t.Fatalf("snapshot unread = %v, want none", snap.Unread)
			}
		})
	}
}

func TestLaunchRulesReadWhenWiredAndSilentWhenNot(t *testing.T) {
	repo := &machineOverviewFakeRepo{machines: []machinesports.OverviewMachineRow{{ID: 10, Name: "devbox", OwnerUserID: 1}}}

	unwired := NewService(Stores{Overview: repo, OverviewInventory: repo, OverviewAccounts: repo})
	snap, err := unwired.GetMachinesOverviewSnapshot(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.LaunchRules) != 0 || len(snap.DetailsByMachine[10].Unread) != 0 {
		t.Fatalf("unwired: rules %v, unread %v, want neither", snap.LaunchRules, snap.DetailsByMachine[10].Unread)
	}

	wired := NewService(Stores{Overview: repo, OverviewInventory: repo, OverviewAccounts: repo})
	wired.SetLaunchRules(func(context.Context, int64) (domain.OwnerLaunchRules, error) {
		return domain.OwnerLaunchRules{Accounts: []domain.ToolAccount{{ID: 5}}}, nil
	})
	snap, err = wired.GetMachinesOverviewSnapshot(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rules := snap.LaunchRules[1]; rules == nil || len(rules.Accounts) != 1 {
		t.Fatalf("wired: rules = %v, want the owner's rules", rules)
	}
	if len(snap.DetailsByMachine[10].Unread) != 0 {
		t.Fatalf("wired: machine unread = %v, want none", snap.DetailsByMachine[10].Unread)
	}
}
