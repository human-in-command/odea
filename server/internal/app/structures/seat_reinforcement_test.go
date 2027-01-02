package structures

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type reinforcementTestStore struct {
	followedStore
	work         domain.CrewWork
	claimed      map[int64]bool
	crewRepo     string
	holders      []domain.ReinforcementHolder
	machines     []domain.ReinforcementMachine
	alerts       map[domain.SeatKey]domain.ReinforcementAlert
	cleared      []domain.SeatKey
	observations []domain.StructureObservation
	candidates   []domain.ReinforcementIdleCandidate
	idleMarks    map[int64]*time.Time
	told         map[int64][]string
	launched     []domain.ReinforcementLaunchRequest
	launchErrs   map[string]error
	stopped      []domain.StoppingSession
	aboveID      int64
}

func (store *reinforcementTestStore) ReadCrewWork(context.Context, int64, domain.AskedGesture) (domain.CrewWork, bool, error) {
	return store.work, true, nil
}

func (store *reinforcementTestStore) FollowAgreements(context.Context, domain.CrewWork) (int, error) {
	return 0, nil
}

func (store *reinforcementTestStore) ListClaimedCallingRequests(context.Context, int64) (map[int64]bool, error) {
	return store.claimed, nil
}

func (store *reinforcementTestStore) ReadReinforcementSources(context.Context, int64, int64, domain.SeatKey) (string, []domain.ReinforcementHolder, []domain.ReinforcementMachine, error) {
	return store.crewRepo, store.holders, store.machines, nil
}

func (store *reinforcementTestStore) GetReinforcementAlert(_ context.Context, _ int64, seat domain.SeatKey) (*domain.ReinforcementAlert, error) {
	alert, found := store.alerts[seat]
	if !found {
		return nil, nil
	}
	copyAlert := alert
	return &copyAlert, nil
}

func (store *reinforcementTestStore) SaveReinforcementAlert(_ context.Context, alert domain.ReinforcementAlert) error {
	if store.alerts == nil {
		store.alerts = map[domain.SeatKey]domain.ReinforcementAlert{}
	}
	store.alerts[alert.Seat] = alert
	return nil
}

func (store *reinforcementTestStore) ClearReinforcementAlert(_ context.Context, _ int64, seat domain.SeatKey) error {
	store.cleared = append(store.cleared, seat)
	delete(store.alerts, seat)
	return nil
}

func (store *reinforcementTestStore) RecordReinforcementObservation(_ context.Context, observed domain.StructureObservation, lastRequestID int64) (bool, error) {
	if store.alerts == nil {
		store.alerts = map[domain.SeatKey]domain.ReinforcementAlert{}
	}
	if existing, found := store.alerts[observed.AuthorSeat]; found && existing.AlreadyObserved(lastRequestID) {
		return false, nil
	}
	store.observations = append(store.observations, observed)
	last := lastRequestID
	store.alerts[observed.AuthorSeat] = domain.ReinforcementAlert{
		CrewID: observed.CrewID, Seat: observed.AuthorSeat, Reason: domain.ReinforcementObserved, ToldAt: observed.At, LastRequestID: &last,
	}
	return true, nil
}

func (store *reinforcementTestStore) ListReinforcementIdleCandidates(context.Context, int64, time.Time) ([]domain.ReinforcementIdleCandidate, error) {
	return store.candidates, nil
}

func (store *reinforcementTestStore) SetReinforcementIdleSince(_ context.Context, holdID int64, idleSince *time.Time) error {
	if store.idleMarks == nil {
		store.idleMarks = map[int64]*time.Time{}
	}
	store.idleMarks[holdID] = idleSince
	return nil
}

func (store *reinforcementTestStore) ChooseLeastLoaded(_ context.Context, lineages []int64) (int64, error) {
	if len(lineages) == 0 {
		return 0, nil
	}
	if store.aboveID > 0 {
		return store.aboveID, nil
	}
	return lineages[0], nil
}

func (store *reinforcementTestStore) ReadRelayActor(context.Context, int64) (domain.Actor, bool, error) {
	return domain.Actor{}, false, nil
}

func (store *reinforcementTestStore) ReadSessionRolesByAddress(context.Context, int64, []string) (map[string]string, error) {
	return nil, nil
}

func (store *reinforcementTestStore) TellRelay(_ context.Context, sessionID int64, line string, _ time.Time) error {
	if store.told == nil {
		store.told = map[int64][]string{}
	}
	store.told[sessionID] = append(store.told[sessionID], line)
	return nil
}

func (store *reinforcementTestStore) LaunchSeatReinforcement(_ context.Context, request domain.ReinforcementLaunchRequest) (int64, error) {
	store.launched = append(store.launched, request)
	if err := store.launchErrs[request.Target.MachineName]; err != nil {
		return 0, err
	}
	return int64(len(store.launched) + 500), nil
}

func (store *reinforcementTestStore) StopSeatSession(_ context.Context, session domain.StoppingSession) error {
	store.stopped = append(store.stopped, session)
	return nil
}

func newReinforcementWorkFixture(threshold, atMost int, sessions []domain.CrewSession) domain.CrewWork {
	return domain.CrewWork{
		CrewID:      7,
		StructureID: 3,
		Version:     2,
		Mode:        domain.CrewBlocks,
		IsValidated: true,
		Situation: domain.CrewSituation{
			Owner: 1,
			Plan: domain.StructurePlan{
				Seats: []domain.Seat{
					{Key: "lead", Name: "Lead", HeldBy: domain.PlanCount{AtMost: 1}, Levels: domain.SeatLevels{Highest: domain.CognitiveLevelAdvanced}},
					{
						Key:          "desk",
						Name:         "Technical",
						Above:        "lead",
						HeldBy:       domain.PlanCount{AtMost: atMost},
						ReinforceAt:  &threshold,
						Levels:       domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelAdvanced},
						AnswerWithin: domain.PlanDuration(time.Hour),
					},
				},
			},
			Sessions: sessions,
		},
	}
}

func deskAwaitedFixture(messageID, threadID, lineage int64, postedAt time.Time) domain.AwaitedRequest {
	return domain.AwaitedRequest{
		StatusID: messageID + 100,
		Request:  domain.RequestFollowupRequest{MessageID: messageID, ThreadID: threadID, PostedAt: postedAt},
		Holder: domain.GestureActor{
			Account: 1,
			Lineage: lineage,
			Session: lineage,
			Hold:    domain.SeatHold{CrewID: 7, Seat: "desk"},
		},
		Wait: domain.SeatWait{Seat: "desk", AskedAt: postedAt},
	}
}

func TestSeatFollowerLaunchesReinforcementWithMachineFallback(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	recent := now.Add(-30 * time.Second)
	outside := domain.Conflict(apiv3.CodeStructureRefuses, "no model of level", "configure one")
	outside.Cause = domain.ErrOutsideLevels

	store := &reinforcementTestStore{
		followedStore: followedStore{
			followed: []domain.FollowedCrew{{ID: 7, Owner: 1}},
			requests: []domain.AwaitedRequest{
				deskAwaitedFixture(101, 5, 20, now),
				deskAwaitedFixture(102, 5, 20, now.Add(time.Minute)),
				deskAwaitedFixture(103, 6, 20, now.Add(2*time.Minute)),
			},
		},
		work: newReinforcementWorkFixture(2, 3, []domain.CrewSession{
			{Lineage: 10, Seat: "lead", CanAnswer: true},
			{Lineage: 20, Seat: "desk", CanAnswer: true},
		}),
		crewRepo: "shop-repo",
		holders:  []domain.ReinforcementHolder{{MachineID: 1, MachineName: "box-a", Repo: "shop-repo", CWD: "/work/shop"}},
		machines: []domain.ReinforcementMachine{
			{MachineID: 1, MachineName: "box-a", ConnectorSeenAt: &recent, DeclaredRepos: []string{"shop-repo"}},
			{MachineID: 2, MachineName: "box-b", ConnectorSeenAt: &recent, DeclaredRepos: []string{"shop-repo"}},
		},
		launchErrs: map[string]error{"box-a": outside},
	}
	follower := NewSeatFollower(store, store, store, store, ports.NewFakeClock(now))
	follower.SetReinforcer(store, store, store, store, store)

	count, err := follower.FollowSeatWaits(t.Context())
	if err != nil || count != 1 {
		t.Fatalf("FollowSeatWaits = (%d, %v), want (1, nil)", count, err)
	}
	if len(store.launched) != 2 || store.launched[0].Target.MachineName != "box-a" || store.launched[1].Target.MachineName != "box-b" {
		t.Fatalf("launched targets = %+v, want box-a then box-b", store.launched)
	}
	got := store.launched[1]
	if got.Reinforcement.CallingRequestID == nil || *got.Reinforcement.CallingRequestID != 103 ||
		got.Reinforcement.Origin.Constraint != string(domain.SeatConstraintReinforcement) ||
		got.Level != domain.CognitiveLevelStandard || got.Role != "Technical" {
		t.Errorf("launch request = %+v", got)
	}
	if len(store.told) != 0 {
		t.Errorf("unexpected alerts: %+v", store.told)
	}
	if !slices.Contains(store.signals, "user_1 structures.changed") {
		t.Errorf("signals = %v, want user_1 structures.changed", store.signals)
	}
}

func TestSeatFollowerAlertsAboveOnceAndResetsWhenCleared(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	store := &reinforcementTestStore{
		followedStore: followedStore{
			followed: []domain.FollowedCrew{{ID: 7, Owner: 1}},
			requests: []domain.AwaitedRequest{
				deskAwaitedFixture(101, 5, 20, now),
				deskAwaitedFixture(102, 5, 20, now.Add(time.Minute)),
				deskAwaitedFixture(103, 5, 20, now.Add(2*time.Minute)),
			},
		},
		work: newReinforcementWorkFixture(1, 2, []domain.CrewSession{
			{Lineage: 10, Seat: "lead", CanAnswer: true},
			{Lineage: 20, Seat: "desk", CanAnswer: true},
			{Lineage: 21, Seat: "desk", CanAnswer: true},
		}),
		aboveID: 10,
	}
	follower := NewSeatFollower(store, store, store, store, ports.NewFakeClock(now))
	follower.SetReinforcer(store, store, store, store, store)

	count, err := follower.FollowSeatWaits(t.Context())
	if err != nil || count != 1 || len(store.told[10]) != 1 || !strings.Contains(store.told[10][0], "no free place") {
		t.Fatalf("first tick = (%d, %v), told = %+v", count, err, store.told)
	}
	count, err = follower.FollowSeatWaits(t.Context())
	if err != nil || count != 0 || len(store.told[10]) != 1 {
		t.Fatalf("second tick should not repeat alert: (%d, %v), told = %+v", count, err, store.told)
	}

	store.requests = store.requests[:1]
	if _, err := follower.FollowSeatWaits(t.Context()); err != nil {
		t.Fatalf("overload cleared tick: %v", err)
	}
	if _, exists := store.alerts["desk"]; exists {
		t.Fatalf("alert should be cleared when overload resolves: %+v", store.alerts)
	}

	store.requests = []domain.AwaitedRequest{
		deskAwaitedFixture(201, 5, 20, now),
		deskAwaitedFixture(202, 5, 20, now.Add(time.Minute)),
		deskAwaitedFixture(203, 5, 20, now.Add(2*time.Minute)),
	}
	count, err = follower.FollowSeatWaits(t.Context())
	if err != nil || count != 1 || len(store.told[10]) != 2 {
		t.Fatalf("new peak should alert once again: (%d, %v), told = %+v", count, err, store.told)
	}
}

func TestSeatFollowerAlertsNoAgentOnceAndHandlesConcurrentDedup(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	store := &reinforcementTestStore{
		followedStore: followedStore{
			followed: []domain.FollowedCrew{{ID: 7, Owner: 1}},
			requests: []domain.AwaitedRequest{
				deskAwaitedFixture(101, 5, 20, now),
				deskAwaitedFixture(102, 5, 20, now.Add(time.Minute)),
				deskAwaitedFixture(103, 5, 20, now.Add(2*time.Minute)),
			},
		},
		work: newReinforcementWorkFixture(2, 3, []domain.CrewSession{
			{Lineage: 10, Seat: "lead", CanAnswer: true},
			{Lineage: 20, Seat: "desk", CanAnswer: true},
		}),
		aboveID: 10,
	}
	follower := NewSeatFollower(store, store, store, store, ports.NewFakeClock(now))
	follower.SetReinforcer(store, store, store, store, store)

	count, err := follower.FollowSeatWaits(t.Context())
	if err != nil || count != 1 || len(store.told[10]) != 1 || !strings.Contains(store.told[10][0], "no agent of its level") {
		t.Fatalf("no online machine = (%d, %v), told = %+v", count, err, store.told)
	}
	count, err = follower.FollowSeatWaits(t.Context())
	if err != nil || count != 0 || len(store.told[10]) != 1 {
		t.Fatalf("second no-agent tick should not re-alert: (%d, %v), told = %+v", count, err, store.told)
	}

	recent := now.Add(-10 * time.Second)
	store.crewRepo = "shop-repo"
	store.machines = []domain.ReinforcementMachine{{MachineID: 1, MachineName: "box-a", ConnectorSeenAt: &recent, DeclaredRepos: []string{"shop-repo"}}}
	outside := domain.Conflict(apiv3.CodeStructureRefuses, "no model of level", "configure one")
	outside.Cause = domain.ErrOutsideLevels
	store.launchErrs = map[string]error{"box-a": outside}
	count, err = follower.FollowSeatWaits(t.Context())
	if err != nil || count != 0 || len(store.launched) != 0 {
		t.Fatalf("same peak after NoAgent must not retry launch: count=%d, err=%v, launched=%d", count, err, len(store.launched))
	}

	store.requests = append(store.requests, deskAwaitedFixture(104, 5, 20, now.Add(3*time.Minute)))
	count, err = follower.FollowSeatWaits(t.Context())
	if err != nil || count != 0 || len(store.launched) != 1 || len(store.told[10]) != 1 {
		t.Fatalf("new request 104 should retry once without re-alerting above: count=%d, err=%v, launched=%d, told=%+v", count, err, len(store.launched), store.told)
	}
	count, err = follower.FollowSeatWaits(t.Context())
	if err != nil || count != 0 || len(store.launched) != 1 {
		t.Fatalf("repeat tick at 104 must not retry again: launched=%d", len(store.launched))
	}

	store.launchErrs = map[string]error{"box-a": domain.ErrReinforcementNotNeeded}
	store.alerts = nil
	count, err = follower.FollowSeatWaits(t.Context())
	if err != nil || count != 0 || len(store.told[10]) != 1 {
		t.Fatalf("concurrent ErrReinforcementNotNeeded should silently skip: (%d, %v), told = %+v", count, err, store.told)
	}

	store.launchErrs = map[string]error{"box-a": errors.New("database unreachable")}
	if _, err := follower.FollowSeatWaits(t.Context()); err == nil {
		t.Fatal("unexpected backend error should be returned, not masked as no_agent")
	}
}

func TestSeatFollowerObserveModeRecordsOncePerCallingRequest(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	work := newReinforcementWorkFixture(2, 3, []domain.CrewSession{
		{Lineage: 10, Seat: "lead", CanAnswer: true},
		{Lineage: 20, Seat: "desk", CanAnswer: true},
	})
	work.Mode = domain.CrewObserves
	store := &reinforcementTestStore{
		followedStore: followedStore{
			followed: []domain.FollowedCrew{{ID: 7, Owner: 1}},
			requests: []domain.AwaitedRequest{
				deskAwaitedFixture(101, 5, 20, now),
				deskAwaitedFixture(102, 5, 20, now.Add(time.Minute)),
				deskAwaitedFixture(103, 6, 20, now.Add(2*time.Minute)),
			},
		},
		work:    work,
		aboveID: 10,
	}
	follower := NewSeatFollower(store, store, store, store, ports.NewFakeClock(now))
	follower.SetReinforcer(store, store, store, store, store)

	count, err := follower.FollowSeatWaits(t.Context())
	if err != nil || count != 1 || len(store.observations) != 1 || len(store.launched) != 0 || len(store.told) != 0 {
		t.Fatalf("first observe tick = (%d, %v), obs=%+v, launched=%d, told=%+v", count, err, store.observations, len(store.launched), store.told)
	}
	count, err = follower.FollowSeatWaits(t.Context())
	if err != nil || count != 0 || len(store.observations) != 1 {
		t.Fatalf("second observe tick must deduplicate: (%d, %v), obs=%d", count, err, len(store.observations))
	}
}

func TestSeatFollowerIdleLifecycleMarksClearsAndStopsReinforcement(t *testing.T) {
	base := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	store := &reinforcementTestStore{
		followedStore: followedStore{followed: []domain.FollowedCrew{{ID: 7, Owner: 1}}},
		work: newReinforcementWorkFixture(2, 3, []domain.CrewSession{
			{Lineage: 10, Seat: "lead", CanAnswer: true},
			{Lineage: 20, Seat: "desk", CanAnswer: true},
			{Lineage: 21, Seat: "desk", CanAnswer: true},
		}),
		candidates: []domain.ReinforcementIdleCandidate{
			{HoldID: 1, ActionID: 90, CrewID: 7, OwnerUserID: 1, Seat: "desk", SessionID: 21, LineageID: 21},
		},
	}

	follower := NewSeatFollower(store, store, store, store, ports.NewFakeClock(base))
	follower.SetReinforcer(store, store, store, store, store)
	if count, err := follower.FollowSeatWaits(t.Context()); err != nil || count != 0 {
		t.Fatalf("first idle tick = (%d, %v)", count, err)
	}
	marked := store.idleMarks[1]
	if marked == nil || !marked.Equal(base) {
		t.Fatalf("expected idle mark at %v, got %v", base, marked)
	}

	store.candidates[0].IdleSince = marked
	store.candidates[0].HasActiveThread = true
	follower.clock = ports.NewFakeClock(base.Add(30 * time.Minute))
	if _, err := follower.FollowSeatWaits(t.Context()); err != nil {
		t.Fatalf("busy clear tick: %v", err)
	}
	if store.idleMarks[1] != nil {
		t.Fatalf("expected idle mark cleared when thread active, got %v", store.idleMarks[1])
	}

	store.candidates[0].HasActiveThread = false
	store.candidates[0].IdleSince = marked
	follower.clock = ports.NewFakeClock(base.Add(time.Hour))
	count, err := follower.FollowSeatWaits(t.Context())
	if err != nil || count != 1 || len(store.stopped) != 1 {
		t.Fatalf("stop tick = (%d, %v), stopped = %+v", count, err, store.stopped)
	}
	if got := store.stopped[0]; got.SessionID != 21 || got.Reason != domain.ReinforcementStopReason {
		t.Errorf("stopped session = %+v", got)
	}
}

func TestSeatFollowerIdleSkippedWhenObserveUnvalidatedOrPaused(t *testing.T) {
	base := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	elapsed := base.Add(-2 * time.Hour)
	for name, configure := range map[string]func(*domain.CrewWork){
		"observe":     func(work *domain.CrewWork) { work.Mode = domain.CrewObserves },
		"unvalidated": func(work *domain.CrewWork) { work.IsValidated = false },
		"paused": func(work *domain.CrewWork) {
			work.Situation.Absences = []domain.CrewAbsence{{Seat: "lead", PauseLifted: false}}
		},
	} {
		work := newReinforcementWorkFixture(2, 3, []domain.CrewSession{
			{Lineage: 10, Seat: "lead", CanAnswer: true},
			{Lineage: 20, Seat: "desk", CanAnswer: true},
			{Lineage: 21, Seat: "desk", CanAnswer: true},
		})
		configure(&work)
		store := &reinforcementTestStore{
			followedStore: followedStore{followed: []domain.FollowedCrew{{ID: 7, Owner: 1}}},
			work:          work,
			candidates: []domain.ReinforcementIdleCandidate{
				{HoldID: 1, ActionID: 90, CrewID: 7, OwnerUserID: 1, Seat: "desk", SessionID: 21, LineageID: 21},
				{HoldID: 2, ActionID: 91, CrewID: 7, OwnerUserID: 1, Seat: "desk", SessionID: 22, LineageID: 22, IdleSince: &elapsed},
			},
		}
		follower := NewSeatFollower(store, store, store, store, ports.NewFakeClock(base))
		follower.SetReinforcer(store, store, store, store, store)
		count, err := follower.FollowSeatWaits(t.Context())
		if err != nil || count != 0 || len(store.idleMarks) != 0 || len(store.stopped) != 0 {
			t.Errorf("%s: count=%d, err=%v, idleMarks=%+v, stopped=%+v", name, count, err, store.idleMarks, store.stopped)
		}
	}
}
