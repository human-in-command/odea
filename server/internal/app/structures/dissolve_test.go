package structures

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestDissolutionStopsLaunchedSparesManualAndClosesOnlyCreatedThreads(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	ctx := context.Background()
	store.launched = map[int64]bool{52: true}
	linkedAt := testNow.Add(-time.Hour)
	store.opened[1].origin.LinkedAt = &linkedAt
	store.opened = append(store.opened, &openedThread{
		origin: domain.CrewThreadOrigin{ThreadID: 3, CrewID: 1, StructureID: 1, Version: 1, Kind: domain.StructureObjectTemplate, Key: "incident"},
	})
	store.work = domain.SeatWork{Requests: []domain.SeatWorkRequest{{MessageID: 900, ThreadID: 1, Subject: "Day to day"}}}

	shown, err := service.Remove(ctx, alice, 1, Decision{})
	if err != nil || len(shown.Crews) != 1 || shown.Crews[0].Waiting == nil || shown.Crews[0].Waiting.Gesture != domain.CrewChangeRemove {
		t.Fatalf("remove waiting = %+v, %v", shown.Crews, err)
	}
	_, err = service.ReadyForAgent(ctx, store.actAs(1, "billing", 52), 1, "", false)
	wantRefusal(t, "ready on waiting removal with open work", err, apiv3.CodeConfirmationRequired)

	store.told = map[int64]string{}
	if _, err := service.ApplyWaiting(ctx, alice, 1); err != nil {
		t.Fatalf("apply waiting removal: %v", err)
	}
	if len(store.stopping) != 1 || store.stopping[0].SessionID != 52 {
		t.Errorf("stopping = %+v, want only launched session 52", store.stopping)
	}
	if !strings.Contains(store.told[52], "dissolved: your session is being stopped") {
		t.Errorf("launched session told = %q", store.told[52])
	}
	if !strings.Contains(store.told[53], "Go on with your task.") || strings.Contains(store.told[53], "stopped") {
		t.Errorf("manual session told = %q", store.told[53])
	}
	if !store.opened[0].isClosed || store.opened[0].origin.IsKept || store.opened[0].closedLine != "Thread closed: its crew was dissolved." {
		t.Errorf("created standing thread = %+v, want closed (dissolved) and left", store.opened[0])
	}
	if store.opened[1].isClosed || store.opened[1].origin.IsKept {
		t.Errorf("linked standing thread = %+v, want open and detached", store.opened[1])
	}
	if !store.opened[2].isClosed || store.opened[2].closedLine != "Thread closed: its crew was dissolved." {
		t.Errorf("created template thread = %+v, want closed (dissolved)", store.opened[2])
	}
}

type dissolvePauseSpy struct {
	store     *memoryStore
	onResume  func() []domain.MissedWakeupNotice
	callCount int
}

func (spy *dissolvePauseSpy) SetCrewManualPause(context.Context, int64, *time.Time, domain.SeatKey) error {
	return nil
}

func (spy *dissolvePauseSpy) ClearCrewPause(context.Context, int64) error { return nil }

func (spy *dissolvePauseSpy) LiftCrewAbsences(context.Context, int64, time.Time) (bool, error) {
	return false, nil
}

func (spy *dissolvePauseSpy) ApplyCrewAbsenceDiff(context.Context, int64, domain.CrewPauseDiff) ([]domain.SeatKey, bool, error) {
	return nil, false, nil
}

func (spy *dissolvePauseSpy) PostCrewPauseAlert(context.Context, int64, int64, []domain.SeatKey, time.Time) (int64, error) {
	return 0, nil
}

func (spy *dissolvePauseSpy) ResumeCrewOverdueWakeups(context.Context, int64, time.Time, *time.Location) ([]domain.MissedWakeupNotice, error) {
	spy.callCount++
	if spy.onResume != nil {
		return spy.onResume(), nil
	}
	return nil, nil
}

func TestDissolutionOfPausedCrewResumesSurvivingWakeupsAfterStopAndCloseBeforeLeave(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	ctx := context.Background()
	pausedAt := testNow.Add(-time.Hour)
	store.crews[0].Mode = domain.CrewBlocks
	store.crews[0].PausedAt = &pausedAt
	linkedAt := testNow.Add(-2 * time.Hour)
	store.opened[1].origin.LinkedAt = &linkedAt
	if err := store.CreatePlanWakeups(ctx, domain.CrewThreadOrigin{CrewID: 1, ThreadID: 1}, []domain.Wakeup{
		{ThreadID: 1, Body: "Daily standup", State: string(domain.WakeupStateActive)},
	}); err != nil {
		t.Fatalf("create plan wakeup: %v", err)
	}

	var planStoppedAtResume, createdClosedAtResume, linkedKeptAtResume, linkedOpenAtResume, seatsHeldAtResume bool
	spy := &dissolvePauseSpy{
		store: store,
		onResume: func() []domain.MissedWakeupNotice {
			planStoppedAtResume = store.wakeups[0].State == string(domain.WakeupStateStopped)
			createdClosedAtResume = store.opened[0].isClosed && store.opened[0].closedLine == "Thread closed: its crew was dissolved."
			linkedKeptAtResume = store.opened[1].origin.IsKept
			linkedOpenAtResume = !store.opened[1].isClosed
			seatsHeldAtResume = len(store.seated) > 0
			return []domain.MissedWakeupNotice{{ThreadID: 2, WakeupID: 77, Number: 1, MessageID: 404}}
		},
	}
	service.SetCrewPauses(spy, time.UTC)

	store.signals = nil
	if _, err := service.Remove(ctx, alice, 1, Decision{IsAppliedNow: true}); err != nil {
		t.Fatalf("remove paused crew: %v", err)
	}
	if spy.callCount != 1 {
		t.Fatalf("ResumeCrewOverdueWakeups calls = %d, want 1", spy.callCount)
	}
	if !planStoppedAtResume {
		t.Error("plan wakeups were still active when ResumeCrewOverdueWakeups ran")
	}
	if !createdClosedAtResume {
		t.Error("created standing thread was not closed with dissolution message before ResumeCrewOverdueWakeups")
	}
	if !linkedKeptAtResume || !linkedOpenAtResume {
		t.Error("linked standing thread was masked or closed before ResumeCrewOverdueWakeups")
	}
	if !seatsHeldAtResume {
		t.Error("seats were already freed before ResumeCrewOverdueWakeups")
	}
	if store.opened[1].origin.IsKept || store.opened[1].isClosed {
		t.Errorf("linked thread after dissolve = %+v, want open and detached", store.opened[1])
	}
	if !slices.Contains(store.signals, "thread_2 wakeup.stopped") || !slices.Contains(store.signals, "user_1 wakeup.stopped") {
		t.Errorf("signals = %v, want missed wakeup notice published for linked thread 2", store.signals)
	}
}

func TestCancelWaitingRemoval(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	ctx := context.Background()

	_, err := service.CancelWaiting(ctx, helper, 1)
	wantRefusal(t, "agent cancels waiting", err, apiv3.CodeAccessDenied)
	_, err = service.CancelWaiting(ctx, alice, 1)
	wantRefusal(t, "no waiting change", err, apiv3.CodeStructureRefuses)

	validated(t, service, 1, withoutBilling())
	_, err = service.CancelWaiting(ctx, alice, 1)
	wantRefusal(t, "non-removal waiting change", err, apiv3.CodeStructureRefuses)

	if _, err := service.Remove(ctx, alice, 1, Decision{}); err != nil {
		t.Fatalf("remove waiting: %v", err)
	}
	store.signals = nil
	store.told = map[int64]string{}
	shown, err := service.CancelWaiting(ctx, alice, 1)
	if err != nil || len(shown.Crews) != 1 || shown.Crews[0].Waiting != nil {
		t.Fatalf("cancel waiting = %+v, %v", shown.Crews, err)
	}
	if !slices.Equal(store.signals, []string{"user_1 structures.changed"}) {
		t.Errorf("signals = %v", store.signals)
	}
	if !strings.Contains(store.told[51], "cancelled") {
		t.Errorf("told = %q", store.told[51])
	}
}

func TestArchiveWithDissolveBridge(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, supportDraft())

	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install 1: %v", err)
	}
	store.seat(1, "desk", 51)
	store.launched = map[int64]bool{51: true}

	if _, err := service.ArchiveWithDissolve(ctx, helper, structure, "Done", true); err == nil {
		t.Fatal("agent allowed to dissolve and archive")
	}
	shown, err := service.ArchiveWithDissolve(ctx, alice, structure, "Closing shop", true)
	if err != nil || shown.Record.ArchivedAt == nil || len(shown.Crews) != 0 {
		t.Fatalf("archive with 1 crew = %+v, %v", shown, err)
	}
	if len(store.stopping) != 1 || store.stopping[0].SessionID != 51 || !store.opened[0].isClosed {
		t.Errorf("dissolution side effects missing: stopping=%+v opened=%+v", store.stopping, store.opened[0])
	}

	second := created(t, service, alice, supportDraft())
	for _, name := range []string{"Alpha", "Beta"} {
		if _, err := service.Install(ctx, alice, CrewSetup{StructureID: second, Version: 1, Name: name, Mode: domain.CrewObserves}); err != nil {
			t.Fatalf("install %s: %v", name, err)
		}
	}
	_, err = service.ArchiveWithDissolve(ctx, alice, second, "Too many", true)
	wantRefusal(t, "archive with 2 crews", err, apiv3.CodeStructureFollowed)
	if store.records[second-1].ArchivedAt != nil {
		t.Error("structure archived despite 2 active crews")
	}
}

func TestRemovalPreviewAndForYouCard(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, supportDraft())
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	stale := testNow.Add(-time.Hour)
	store.removalFact = domain.CrewRemovalFacts{
		ActiveCrewCount:   1,
		PendingAgreements: 2,
		OpenRequests:      3,
		ScheduledWakeups:  1,
		Sessions: []domain.CrewRemovalSessionFact{
			{SessionID: 51, ActionID: 9, Seat: "desk", MachineName: "laptop", ConnectorSeenAt: &stale, IsLaunched: true},
		},
	}

	_, err := service.RemovalPreview(ctx, helper, 1)
	wantRefusal(t, "agent preview", err, apiv3.CodeAccessDenied)
	if _, err := service.RemovalPreview(ctx, bob, 1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("other user preview = %v, want ErrNotFound", err)
	}
	preview, err := service.RemovalPreview(ctx, alice, 1)
	if err != nil || preview.CrewID != 1 || preview.StructureName != "Support" ||
		len(preview.StoppingSessions) != 1 || preview.StoppingSessions[0].SeatName != "Front desk" ||
		!slices.Equal(preview.OfflineMachines, []string{"laptop"}) {
		t.Fatalf("preview = %+v, %v", preview, err)
	}

	store.caller.CrewID = 1
	if _, err := service.Remove(ctx, helper, 1, Decision{Reason: "Closing"}); err != nil {
		t.Fatalf("agent ask remove: %v", err)
	}
	cards, err := service.PendingRequests(ctx, alice.UserID)
	if err != nil || len(cards) != 1 || cards[0].RemovalPreview == nil || cards[0].RemovalPreview.CrewID != 1 {
		t.Fatalf("for-you cards = %+v, %v", cards, err)
	}
}
