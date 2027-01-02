package launch

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type launchGuardObsStore struct {
	around   domain.GestureSurroundings
	works    map[int64]domain.CrewWork
	recorded []domain.StructureObservation
}

func (s *launchGuardObsStore) ReadGestureSurroundings(context.Context, domain.AskedGesture) (domain.GestureSurroundings, error) {
	return s.around, nil
}

func (s *launchGuardObsStore) ReadCrewWork(_ context.Context, crewID int64, _ domain.AskedGesture) (domain.CrewWork, bool, error) {
	w, ok := s.works[crewID]
	return w, ok, nil
}

func (s *launchGuardObsStore) RecordObservations(_ context.Context, observations []domain.StructureObservation) error {
	s.recorded = append(s.recorded, observations...)
	return nil
}

type launchGuardThreads struct {
	origin domain.CrewThreadOrigin
}

func (t launchGuardThreads) FindCrewThread(context.Context, int64) (domain.CrewThreadOrigin, bool, error) {
	return t.origin, t.origin.CrewID != 0, nil
}

func (t launchGuardThreads) ListOpenCrewThreads(context.Context, int64) ([]domain.CrewThreadOrigin, error) {
	return nil, nil
}

func (t launchGuardThreads) ListThreadAnswers(context.Context, int64, int64) ([]domain.CrewAnswer, error) {
	return nil, nil
}

func newLaunchGuardObserver(store *launchGuardObsStore, origin domain.CrewThreadOrigin) *shared.GestureObserver {
	obs := shared.NewGestureObserver(stubTxManager{}, store, ports.NewFakeClock(time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)), slog.New(slog.NewTextHandler(io.Discard, nil)))
	obs.SetCrewThreads(launchGuardThreads{origin: origin})
	return obs
}

func TestLaunchSessionStructureBarrierBeforeConfirmRunning(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := int64(1)
	agentID, sessID := int64(22), int64(50)
	crewID := int64(40)
	threadID := int64(101)
	installations := []domain.Installation{
		{ID: 1, MachineID: 10, Tool: "claude-code",
			Accounts: []domain.InstallationAccount{{ToolAccountID: 7, Models: []byte(`["claude-sonnet-5-5"]`)}}},
	}
	actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: agentID, SessionID: sessID, MachineID: 10, MachineName: "workstation"}
	input := LaunchSessionInput{ThreadID: threadID, Machine: "workstation", Level: "standard", Role: "Builder", Seat: "desk"}

	newFixture := func(mode domain.CrewMode) (*Service, *launchGuardObsStore) {
		svc, repo, _ := newSpawnCatalogTestEnv(installations, map[int64]domain.Thread{threadID: {ID: threadID, State: domain.ThreadStateOpen, OwnerUserID: &ownerID}}, nil)
		svc.messaging = nil
		repo.toolAccounts = []domain.ToolAccount{
			{ID: 7, OwnerUserID: ownerID, Provider: "anthropic", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
		}
		repo.aliveChainLaunch = &domain.Action{
			ID: 42, State: domain.ActionStateRequested,
			Parameters: []byte(`{"tool":"claude-code","model":"claude-sonnet-5-5","choice":"odea","thread_id":101,"role":"Builder"}`),
		}
		store := &launchGuardObsStore{
			around: domain.GestureSurroundings{
				Asked: []domain.GestureActor{{
					Asked:   domain.RecordedActor{Agent: agentID, Session: sessID},
					Session: sessID,
					Account: ownerID,
					Lineage: 3,
					Hold:    domain.SeatHold{CrewID: crewID, Seat: "worker"},
				}},
			},
			works: map[int64]domain.CrewWork{
				crewID: {
					CrewID:      crewID,
					StructureID: 4,
					Version:     2,
					Mode:        mode,
					Situation: domain.CrewSituation{
						CrewID:   crewID,
						Owner:    ownerID,
						Sessions: []domain.CrewSession{{Seat: "worker", Lineage: 3}},
						Plan: domain.StructurePlan{
							Seats: []domain.Seat{{Key: "worker"}, {Key: "desk", Above: "other"}},
						},
					},
				},
			},
		}
		origin := domain.CrewThreadOrigin{ThreadID: threadID, CrewID: crewID, Kind: domain.StructureObjectThread, Key: "daily", IsKept: true}
		svc.SetGestureObserver(newLaunchGuardObserver(store, origin))
		return svc, store
	}

	t.Run("block mode returns structure_refuses before launch_chain_running", func(t *testing.T) {
		svc, _ := newFixture(domain.CrewBlocks)
		_, err := svc.LaunchSession(ctx, actor, input)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeStructureRefuses {
			t.Fatalf("expected 409 structure_refuses, got %v", err)
		}
	})

	t.Run("observe mode records 0 observations on 409 launch_chain_running and 1 on retry with ConfirmRunning", func(t *testing.T) {
		svc, store := newFixture(domain.CrewObserves)
		_, err := svc.LaunchSession(ctx, actor, input)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeLaunchChainRunning {
			t.Fatalf("expected 409 launch_chain_running, got %v", err)
		}
		if len(store.recorded) != 0 {
			t.Fatalf("expected 0 recorded observations on 409, got %d", len(store.recorded))
		}

		inConfirm := input
		inConfirm.ConfirmRunning = true
		if _, err := svc.LaunchSession(ctx, actor, inConfirm); err != nil {
			t.Fatalf("retry with ConfirmRunning=true failed: %v", err)
		}
		if len(store.recorded) != 1 {
			t.Fatalf("expected 1 recorded observation after ConfirmRunning=true, got %d", len(store.recorded))
		}
	})
}

func TestLaunchSessionBlockModeWithoutLevel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := int64(1)
	agentID, sessID := int64(22), int64(50)
	crewID := int64(40)
	threadID := int64(101)
	installations := []domain.Installation{
		{ID: 1, MachineID: 10, Tool: "claude-code",
			Accounts: []domain.InstallationAccount{{ToolAccountID: 7, Models: []byte(`["claude-sonnet-5-5"]`)}}},
	}
	actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: agentID, SessionID: sessID, MachineID: 10, MachineName: "workstation"}

	newBlockFixture := func() *Service {
		svc, repo, _ := newSpawnCatalogTestEnv(installations, map[int64]domain.Thread{threadID: {ID: threadID, State: domain.ThreadStateOpen, OwnerUserID: &ownerID}}, nil)
		svc.messaging = nil
		repo.toolAccounts = []domain.ToolAccount{
			{ID: 7, OwnerUserID: ownerID, Provider: "anthropic", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
		}
		store := &launchGuardObsStore{
			around: domain.GestureSurroundings{
				Asked: []domain.GestureActor{{
					Asked:   domain.RecordedActor{Agent: agentID, Session: sessID},
					Session: sessID,
					Account: ownerID,
					Lineage: 3,
					Hold:    domain.SeatHold{CrewID: crewID, Seat: "worker"},
				}},
			},
			works: map[int64]domain.CrewWork{
				crewID: {
					CrewID:      crewID,
					StructureID: 4,
					Version:     2,
					Mode:        domain.CrewBlocks,
					Choices:     []domain.LevelModelChoice{{Tool: "claude-code", ModelID: "claude-sonnet-5-5", LevelRank: domain.StandardRank}},
					Situation: domain.CrewSituation{
						CrewID:   crewID,
						Owner:    ownerID,
						Sessions: []domain.CrewSession{{Seat: "worker", Lineage: 3}},
						Plan: domain.StructurePlan{
							Seats: []domain.Seat{
								{Key: "worker", HeldBy: domain.PlanCount{AtMost: 1}},
								{Key: "desk", Above: "worker", HeldBy: domain.PlanCount{AtMost: 1}, Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelAdvanced}},
							},
						},
					},
				},
			},
		}
		origin := domain.CrewThreadOrigin{ThreadID: threadID, CrewID: crewID, Kind: domain.StructureObjectThread, Key: "daily", IsKept: true}
		svc.SetGestureObserver(newLaunchGuardObserver(store, origin))
		return svc
	}

	t.Run("explicit tool and model without level resolves level from choices and passes block barrier", func(t *testing.T) {
		svc := newBlockFixture()
		if _, err := svc.LaunchSession(ctx, actor, LaunchSessionInput{
			ThreadID: threadID, Machine: "workstation", Tool: "claude-code", Model: "claude-sonnet-5-5", Because: "requested by human", Role: "Builder", Seat: "desk",
		}); err != nil {
			t.Fatalf("expected launch without --level to pass structure barrier, got %v", err)
		}
	})

	t.Run("missing level and missing tool/model returns level_required before structure_refuses", func(t *testing.T) {
		svc := newBlockFixture()
		_, err := svc.LaunchSession(ctx, actor, LaunchSessionInput{
			ThreadID: threadID, Machine: "workstation", Role: "Builder", Seat: "desk",
		})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeLevelRequired {
			t.Fatalf("expected level_required, got %v", err)
		}
	})

	t.Run("new_thread from standing owner thread does not trigger EnterThread on originThreadID", func(t *testing.T) {
		svc := newBlockFixture()
		originThreadID := int64(777)
		if err := svc.observeLaunchBeforePreflights(ctx, actor, LaunchSessionInput{
			Machine: "workstation", Level: "standard", Role: "Builder", Seat: "desk",
			NewThread: &NewThreadSpec{Subject: "Subtask"},
		}, launchPrepared{originThreadID: originThreadID}, domain.StandardRank); err != nil {
			t.Fatalf("expected new_thread launch to skip originThreadID EnterThread, got %v", err)
		}
	})

	t.Run("paused crew or forbidden seat returns structure_refuses before choice_reason_required", func(t *testing.T) {
		svc := newBlockFixture()
		_, err := svc.LaunchSession(ctx, actor, LaunchSessionInput{
			ThreadID: threadID, Machine: "workstation", Tool: "claude-code", Level: "standard", Role: "Builder", Seat: "unknown-seat",
		})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeStructureRefuses {
			t.Fatalf("expected structure_refuses before choice_reason_required, got %v", err)
		}
	})

	t.Run("tool only with because passes pre-check and resolves level", func(t *testing.T) {
		svc := newBlockFixture()
		if _, err := svc.LaunchSession(ctx, actor, LaunchSessionInput{
			ThreadID: threadID, Machine: "workstation", Tool: "claude-code", Because: "requested by human", Role: "Builder", Seat: "desk",
		}); err != nil {
			t.Fatalf("expected --tool with --because to pass block barrier, got %v", err)
		}
	})

	t.Run("effort only with because passes pre-check and resolves level", func(t *testing.T) {
		svc := newBlockFixture()
		if _, err := svc.LaunchSession(ctx, actor, LaunchSessionInput{
			ThreadID: threadID, Machine: "workstation", Reasoning: "high", Because: "requested by human", Role: "Builder", Seat: "desk",
		}); err != nil {
			t.Fatalf("expected --effort with --because to pass block barrier, got %v", err)
		}
	})

	t.Run("numeric or mixed-case level alias is normalized before barrier", func(t *testing.T) {
		svc := newBlockFixture()
		for _, alias := range []string{"20", "Standard"} {
			if _, err := svc.LaunchSession(ctx, actor, LaunchSessionInput{
				ThreadID: threadID, Machine: "workstation", Level: alias, Role: "Builder", Seat: "desk",
			}); err != nil {
				t.Fatalf("expected level alias %q to normalize and pass block barrier, got %v", alias, err)
			}
		}
	})

	t.Run("observeLaunch uses resolved level even when model has lower effort in Choices", func(t *testing.T) {
		setupWithSeat := func(levels domain.SeatLevels) *Service {
			svc, _, _ := newSpawnCatalogTestEnv(installations, map[int64]domain.Thread{threadID: {ID: threadID, State: domain.ThreadStateOpen, OwnerUserID: &ownerID}}, nil)
			svc.messaging = nil
			store := &launchGuardObsStore{
				around: domain.GestureSurroundings{
					Asked: []domain.GestureActor{{
						Asked:   domain.RecordedActor{Agent: agentID, Session: sessID},
						Session: sessID,
						Account: ownerID,
						Lineage: 3,
						Hold:    domain.SeatHold{CrewID: crewID, Seat: "worker"},
					}},
				},
				works: map[int64]domain.CrewWork{
					crewID: {
						CrewID:      crewID,
						StructureID: 4,
						Version:     2,
						Mode:        domain.CrewBlocks,
						Choices: []domain.LevelModelChoice{
							{Tool: "claude-code", ModelID: "claude-haiku-5-5", LevelRank: domain.BasicRank},
							{Tool: "claude-code", ModelID: "claude-haiku-5-5", LevelRank: domain.StandardRank},
						},
						Situation: domain.CrewSituation{
							CrewID:   crewID,
							Owner:    ownerID,
							Sessions: []domain.CrewSession{{Seat: "worker", Lineage: 3}},
							Plan: domain.StructurePlan{
								Seats: []domain.Seat{
									{Key: "worker", HeldBy: domain.PlanCount{AtMost: 1}},
									{Key: "desk", Above: "worker", HeldBy: domain.PlanCount{AtMost: 1}, Levels: levels},
								},
							},
						},
					},
				},
			}
			origin := domain.CrewThreadOrigin{ThreadID: threadID, CrewID: crewID, Kind: domain.StructureObjectThread, Key: "daily", IsKept: true}
			svc.SetGestureObserver(newLaunchGuardObserver(store, origin))
			return svc
		}

		tid := threadID
		chosen := launchCreationInput{
			actor: actor,
			in:    LaunchSessionInput{Seat: "desk", Reasoning: ""},
			sel:   launchSelection{LaunchTarget: domain.LaunchTarget{Tool: "claude-code", Model: "claude-haiku-5-5"}},
			level: domain.CognitiveLevelStandard,
		}
		if err := setupWithSeat(domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelStandard}).observeLaunch(ctx, chosen, &tid); err != nil {
			t.Fatalf("expected standard resolved level to pass standard-only seat, got %v", err)
		}
		err := setupWithSeat(domain.SeatLevels{Highest: domain.CognitiveLevelBasic}).observeLaunch(ctx, chosen, &tid)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeStructureRefuses {
			t.Fatalf("expected structure_refuses on basic-capped seat, got %v", err)
		}
	})
}
