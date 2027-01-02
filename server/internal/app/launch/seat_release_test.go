package launch

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type fakeSeatReleaseStore struct {
	ownerUserID int64
	checkedIDs  []int64
}

func (store *fakeSeatReleaseStore) UnclaimedSeatOwner(_ context.Context, actionID int64) (int64, error) {
	store.checkedIDs = append(store.checkedIDs, actionID)
	return store.ownerUserID, nil
}

type fakeLaunchEventBus struct {
	events []ports.Event
}

func (bus *fakeLaunchEventBus) Publish(_ context.Context, _ string, ev ports.Event) error {
	bus.events = append(bus.events, ev)
	return nil
}

func (bus *fakeLaunchEventBus) Subscribe(context.Context, ...string) (ports.Subscription, error) {
	return nil, nil
}

func hasLiveStructuresChanged(events []ports.Event) bool {
	wantType := string(domain.LiveTypeStructuresChanged)
	for _, ev := range events {
		if ev.Type == wantType {
			return true
		}
	}
	return false
}

func TestReportActionResultReleasesUnclaimedSeatOnTerminalFailure(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		state       string
		wantRelease bool
	}{
		{domain.ActionStateFailed, true},
		{domain.ActionStateRejected, true},
		{domain.ActionStateCancelled, true},
		{domain.ActionStateDone, false},
	} {
		t.Run(tc.state, func(t *testing.T) {
			releases := &fakeSeatReleaseStore{ownerUserID: 7}
			bus := &fakeLaunchEventBus{}
			repo := &turnFailureRepo{
				spawnCatalogTestOrchRepo: &spawnCatalogTestOrchRepo{
					actions: map[int64]domain.Action{},
				},
			}
			action := domain.Action{
				ID:         55,
				Type:       domain.ActionTypeSessionSpawn,
				State:      domain.ActionStateInProgress,
				Parameters: []byte(`{"tool":"claude-code"}`),
			}
			repo.actions[action.ID] = action
			svc := &Service{
				tx:       spawnCatalogTestTx{},
				clock:    ports.NewFakeClock(now),
				bus:      bus,
				accounts: toolaccounts.NewService(spawnCatalogTestTx{}, toolaccounts.Stores{ToolAccounts: repo, Quotas: repo}, nil, nil, nil, ports.NewFakeClock(now)),
				stores: Stores{
					Actions:      repo,
					ToolAccounts: repo,
					SeatReleases: releases,
				},
			}
			actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, PlatformAdmin: true}
			if _, err := svc.ReportActionResult(context.Background(), actor, action.ID, ActionResultInput{State: tc.state}); err != nil {
				t.Fatalf("ReportActionResult: %v", err)
			}
			if got := len(releases.checkedIDs) > 0; got != tc.wantRelease {
				t.Fatalf("checked=%t, want %t (ids=%v)", got, tc.wantRelease, releases.checkedIDs)
			}
			if got := hasLiveStructuresChanged(bus.events); got != tc.wantRelease {
				t.Fatalf("LiveStructuresChanged published=%t, want %t", got, tc.wantRelease)
			}
		})
	}
}

func TestFailUnprovenLaunchReleasesUnclaimedSeat(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	releases := &fakeSeatReleaseStore{ownerUserID: 9}
	bus := &fakeLaunchEventBus{}
	repo := &turnFailureRepo{
		spawnCatalogTestOrchRepo: &spawnCatalogTestOrchRepo{actions: map[int64]domain.Action{}},
	}
	action := domain.Action{ID: 77, Type: domain.ActionTypeSessionSpawn, State: domain.ActionStateDone}
	svc := &Service{
		tx:    spawnCatalogTestTx{},
		clock: ports.NewFakeClock(now),
		bus:   bus,
		stores: Stores{
			Actions:      repo,
			SpawnActions: repo,
			SeatReleases: releases,
		},
	}
	if err := svc.failUnprovenLaunch(context.Background(), action, now); err != nil {
		t.Fatalf("failUnprovenLaunch: %v", err)
	}
	if len(releases.checkedIDs) != 1 || releases.checkedIDs[0] != 77 {
		t.Fatalf("checkedIDs = %v, want [77]", releases.checkedIDs)
	}
	if !hasLiveStructuresChanged(bus.events) {
		t.Fatal("expected LiveStructuresChanged after failUnprovenLaunch")
	}

	bus.events = nil
	if err := svc.failUnprovenLaunch(context.Background(), action, now); err != nil {
		t.Fatalf("repeat failUnprovenLaunch: %v", err)
	}
	if hasLiveStructuresChanged(bus.events) {
		t.Fatal("must not publish LiveStructuresChanged when FailSpawnAction did not transition")
	}
}

func TestFirstTurnFailureReleasesUnclaimedSeat(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	releases := &fakeSeatReleaseStore{ownerUserID: 11}
	bus := &fakeLaunchEventBus{}
	repo := &turnFailureRepo{
		spawnCatalogTestOrchRepo: &spawnCatalogTestOrchRepo{actions: map[int64]domain.Action{}},
	}
	params, _ := json.Marshal(map[string]any{"tool": "claude-code"})
	repo.spawn = domain.Action{
		ID:         88,
		Type:       domain.ActionTypeSessionSpawn,
		State:      domain.ActionStateDone,
		Parameters: params,
	}
	svc := &Service{
		tx:       spawnCatalogTestTx{},
		clock:    ports.NewFakeClock(now),
		bus:      bus,
		sessions: &turnFailureSessions{},
		accounts: toolaccounts.NewService(spawnCatalogTestTx{}, toolaccounts.Stores{ToolAccounts: repo, Quotas: repo}, nil, nil, nil, ports.NewFakeClock(now)),
		stores: Stores{
			Actions:      repo,
			SpawnActions: repo,
			SpawnAttach:  repo,
			Relief:       repo,
			SeatReleases: releases,
		},
	}
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 11, MachineID: 10}
	if _, err := svc.ReportTurnFailure(context.Background(), actor, TurnFailureInput{
		SessionKey: "sess-key-88", Cause: "crashed", FirstTurn: true,
	}); err != nil {
		t.Fatalf("ReportTurnFailure: %v", err)
	}
	if len(releases.checkedIDs) != 1 || releases.checkedIDs[0] != 88 {
		t.Fatalf("checkedIDs = %v, want [88]", releases.checkedIDs)
	}
	if !hasLiveStructuresChanged(bus.events) {
		t.Fatal("expected LiveStructuresChanged after first-turn spawn failure")
	}
}
