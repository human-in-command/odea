package launch

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	launchports "odea/server/internal/ports/launch"
)

type reinforcementLaunchActionStore struct {
	launchports.LaunchRepository
	created []domain.Action
}

func (store *reinforcementLaunchActionStore) CreateAction(_ context.Context, act domain.Action) (domain.Action, error) {
	act.ID = int64(len(store.created) + 700)
	store.created = append(store.created, act)
	return act, nil
}

func TestBoundedLaunchRefusesWhenNoModelWithinSeatLevels(t *testing.T) {
	service, _, _ := reliefEnv(t, reliefParams, nil)
	ctx := shared.WithLevelBounds(context.Background(), domain.SeatLevels{
		Lowest:  domain.CognitiveLevelExpert,
		Highest: domain.CognitiveLevelMax,
	})
	inst := domain.Installation{
		ID:           1,
		MachineID:    10,
		Tool:         "opencode",
		Capabilities: []byte(`{"models":["opencode/muse-ember-1.1-free"]}`),
		Accounts:     []domain.InstallationAccount{{ToolAccountID: 8, Models: []byte(`["opencode/muse-ember-1.1-free"]`)}},
	}
	snap := launchMachineSnapshot{
		available: []domain.Installation{inst},
		declared:  []domain.Installation{inst},
	}
	_, _, err := service.launchArbitrateUnsetToolModel(
		ctx,
		domain.ActorOperator,
		LaunchSessionInput{Role: "Technical"},
		launchRefusalContext{role: "Technical", machineName: "box"},
		"box",
		1,
		domain.ProjectMarks{},
		snap,
		snap.available,
		domain.RankOfCognitiveLevel(domain.CognitiveLevelExpert),
		launchSelection{},
		nil,
	)
	if !errors.Is(err, domain.ErrOutsideLevels) {
		t.Fatalf("bounded arbitration with nil choice: err = %v, want ErrOutsideLevels", err)
	}
}

func TestReinforcementActionUsesOdeaAuthorAndPassesSentinelErrors(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	callingID := int64(42)
	origin := domain.StructureOrigin{
		CrewID: 7, StructureID: 3, Version: 2,
		Kind: domain.StructureObjectSeat, Key: "desk", Constraint: string(domain.SeatConstraintReinforcement),
	}
	rule := &recordedOpeningRule{}
	seats := &askedSeats{}
	actions := &reinforcementLaunchActionStore{}
	service := &Service{
		tx:       spawnCatalogTestTx{},
		clock:    ports.NewFakeClock(now),
		gestures: rule,
		stores: Stores{
			Launches: actions,
			Seats:    seats,
		},
	}
	input := launchCreationInput{
		ownerUserID: 1,
		actor:       domain.Actor{Kind: domain.ActorOperator, UserID: 1},
		in: LaunchSessionInput{
			CrewID: 7,
			Seat:   "desk",
			Role:   "Technical",
			Brief:  "Reinforcement for seat \"Technical\": handle request #42 in thread 5.",
			Level:  string(domain.CognitiveLevelStandard),
		},
		mach: domain.Machine{ID: 3, Name: "box"},
		sel: launchSelection{
			LaunchTarget: domain.LaunchTarget{Tool: "claude-code", Model: "claude-sonnet-4-6"},
		},
		rank:  domain.StandardRank,
		level: domain.CognitiveLevelStandard,
		now:   now,
		reinforcement: &domain.ReinforcementLaunch{
			Origin:           origin,
			CallingRequestID: &callingID,
		},
	}
	res, err := service.createLaunchActionInTx(context.Background(), input)
	if err != nil {
		t.Fatalf("createLaunchActionInTx: %v", err)
	}
	if len(rule.asked) != 0 {
		t.Errorf("reinforcement launch must not observe agent gesture, got %+v", rule.asked)
	}
	if len(actions.created) != 1 {
		t.Fatalf("created %d actions, want 1", len(actions.created))
	}
	act := actions.created[0]
	if act.RequesterKind != domain.RequesterKindOperator || act.RequesterHandle != domain.SystemEventActorName ||
		act.RequesterAgentID != nil || act.RequesterSessionID != nil || act.OriginThreadID != nil {
		t.Errorf("unexpected action requester fields: %+v", act)
	}
	if len(seats.launches) != 1 || seats.launches[0].Reinforcement == nil || seats.launches[0].ActionID != res.action.ID {
		t.Errorf("seat reservation = %+v", seats.launches)
	}

	for _, sentinel := range []error{domain.ErrReinforcementNotNeeded, domain.ErrReinforcementNoPlace} {
		seats.refusal = sentinel
		if _, err := service.reserveLaunchedSeatInTx(context.Background(), input, 99); !errors.Is(err, sentinel) {
			t.Errorf("reserveLaunchedSeatInTx sentinel = %v, want %v", err, sentinel)
		}
	}
}

func TestStopSeatSessionUsesCustomReason(t *testing.T) {
	now := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	sessions := &endWritersSessionStub{detail: domain.SessionDetail{
		Session:     domain.Session{ID: 101, Code: "c101", Adapter: "gemini", LastSeenAt: now},
		MachineID:   5,
		OwnerUserID: 1,
	}}
	actions := &endWritersOrchStub{abandonMoved: true}
	err := newEndWritersTestService(actions, sessions, now).StopSeatSession(context.Background(), domain.StoppingSession{
		SessionID:   101,
		CrewID:      4,
		OwnerUserID: 1,
		Reason:      domain.ReinforcementStopReason,
	})
	if err != nil || len(actions.created) != 1 {
		t.Fatalf("StopSeatSession: %v, %d actions", err, len(actions.created))
	}
	var params struct {
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(actions.created[0].Parameters, &params); err != nil {
		t.Fatalf("unmarshal parameters: %v", err)
	}
	if params.Reason != domain.ReinforcementStopReason {
		t.Errorf("terminate reason = %q, want %q", params.Reason, domain.ReinforcementStopReason)
	}
}

func TestReinforcementRefusesMaxOnlyAndUnregisteredRepository(t *testing.T) {
	service, _, _ := reliefEnv(t, reliefParams, nil)
	_, err := service.LaunchSeatReinforcement(context.Background(), domain.ReinforcementLaunchRequest{
		OwnerUserID: 1,
		CrewID:      7,
		Seat:        "desk",
		Levels:      domain.SeatLevels{Lowest: domain.CognitiveLevelMax, Highest: domain.CognitiveLevelMax},
		Level:       domain.CognitiveLevelMax,
		Role:        "Technical",
		Brief:       "Reinforcement",
		Target:      domain.ReinforcementTarget{MachineName: "workstation"},
	})
	if !errors.Is(err, domain.ErrOutsideLevels) {
		t.Fatalf("max-only reinforcement: err = %v, want ErrOutsideLevels", err)
	}

	insts := []domain.Installation{{
		ID:           1,
		MachineID:    10,
		Tool:         "claude-code",
		Capabilities: []byte(`{"repositories":[{"name":"shop-repo","path":"/srv/shop-repo"}]}`),
	}}
	if !hasReinforcementRepository("shop-repo", "", insts, nil, nil) {
		t.Error("declared repository should be accepted")
	}
	if hasReinforcementRepository("missing-repo", "", insts, nil, nil) {
		t.Error("undeclared repository on fallback machine must be rejected")
	}
	choices := []domain.InventoryChoice{{Kind: "repository", Key: "/srv/confirmed-repo", State: "confirmed"}}
	if !hasReinforcementRepository("confirmed-repo", "", insts, nil, choices) {
		t.Error("confirmed repository path should be accepted")
	}
	if hasReinforcementRepository("", "", insts, nil, choices) {
		t.Error("empty repo and empty cwd must be rejected")
	}
	if !hasReinforcementRepository("", "/srv/confirmed-repo", insts, nil, choices) {
		t.Error("empty repo with confirmed cwd should be accepted")
	}
	if hasReinforcementRepository("", "/srv/unknown", insts, nil, choices) {
		t.Error("empty repo with unknown cwd must be rejected")
	}
}

func TestActionStructureOriginHiddenFromConnector(t *testing.T) {
	act := domain.Action{
		ID:              88,
		Type:            domain.ActionTypeSessionSpawn,
		StructureOrigin: &domain.StructureOrigin{CrewID: 7, StructureID: 3, Version: 2, Kind: domain.StructureObjectSeat, Key: "desk", Constraint: string(domain.SeatConstraintReinforcement)},
		OriginAudience:  domain.CrewAudience{OwnerUserID: 1},
	}
	if got := act.WithOriginFor(domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10}); got.StructureOrigin != nil {
		t.Errorf("machine actor must not see action structure origin: %+v", got.StructureOrigin)
	}
	if got := act.WithOriginFor(domain.Actor{Kind: domain.ActorOperator, UserID: 1}); got.StructureOrigin == nil || got.StructureOrigin.Key != "desk" {
		t.Errorf("owner operator should see action structure origin: %+v", got.StructureOrigin)
	}
}
