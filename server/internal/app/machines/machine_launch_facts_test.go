package machines

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

func TestLaunchFactsReadNoLaunchRulesAndKeepTheMachineReadable(t *testing.T) {
	lastUsed := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	repo := &machineOverviewFakeRepo{
		machines: []machinesports.OverviewMachineRow{{ID: 10, Name: "devbox", OwnerUserID: 1, Capabilities: []byte(`{}`)}},
		tokenByMachine: map[int64]machinesports.MachineTokenActivityRow{
			10: {LastUsedAt: &lastUsed},
		},
	}
	svc := NewService(Stores{Overview: repo, OverviewInventory: repo, OverviewAccounts: repo})
	rulesCalls := 0
	svc.SetLaunchRules(func(context.Context, int64) (domain.OwnerLaunchRules, error) {
		rulesCalls++
		return domain.OwnerLaunchRules{}, errors.New("launch rules read failed")
	})

	snap, err := svc.GetMachinesLaunchFactsSnapshot(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rulesCalls != 0 {
		t.Fatalf("launch rules read %d times for a launch offer, want 0", rulesCalls)
	}
	if repo.choicesCalled {
		t.Fatal("the inventory choices were read for a launch offer")
	}
	if snap.LaunchRules != nil || len(snap.Unread) != 0 {
		t.Fatalf("launch rules %v, snapshot unread %v: want none read", snap.LaunchRules, snap.Unread)
	}
	detail, ok := snap.DetailsByMachine[10]
	if !ok {
		t.Fatal("the machine has no activity detail")
	}
	if slices.Contains(detail.Unread, apiv3.UnreadPartInstallations) {
		t.Fatalf("machine unread = %v: a failed rules read must not make the installations unread", detail.Unread)
	}
	if detail.TokenActivity.LastUsedAt == nil || !detail.TokenActivity.LastUsedAt.Equal(lastUsed) {
		t.Fatalf("token activity = %+v, want the machine's last use", detail.TokenActivity)
	}
}
