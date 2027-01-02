package handoff

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

type handoffGuardObsStore struct {
	around   domain.GestureSurroundings
	works    map[int64]domain.CrewWork
	recorded []domain.StructureObservation
}

func (s *handoffGuardObsStore) ReadGestureSurroundings(context.Context, domain.AskedGesture) (domain.GestureSurroundings, error) {
	return s.around, nil
}

func (s *handoffGuardObsStore) ReadCrewWork(_ context.Context, crewID int64, _ domain.AskedGesture) (domain.CrewWork, bool, error) {
	w, ok := s.works[crewID]
	return w, ok, nil
}

func (s *handoffGuardObsStore) RecordObservations(_ context.Context, observations []domain.StructureObservation) error {
	s.recorded = append(s.recorded, observations...)
	return nil
}

func TestRequestHandoffObserveNoDoubleCountOnConfirmExhausted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	ownerID := int64(1)
	agentID, sessID := int64(10), int64(501)
	crewID := int64(40)

	newFixture := func(mode domain.CrewMode) (*Service, *handoffGuardObsStore) {
		full := 100.0
		resets := now.Add(2 * time.Hour)
		anthropicID := int64(10)
		orchRepo := &lot1aOrchRepo{
			toolAccounts: []domain.ToolAccount{
				{ID: anthropicID, OwnerUserID: ownerID, Provider: "anthropic", Label: "Anthropic Pro", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
			},
			installations: []domain.Installation{
				{ID: 1, MachineID: 10, MachineName: "devbox", Tool: "claude-code", ToolAccountID: &anthropicID, Capabilities: []byte(`{"models":["claude-sonnet-5-5"]}`)},
			},
			quotas: []domain.QuotaWindow{
				{ToolAccountID: anthropicID, WindowName: "week", Utilization: &full, MeasuredAt: now, ResetsAt: &resets},
			},
		}
		machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"devbox": {ID: 10, OwnerUserID: ownerID, Name: "devbox"}}}
		sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{
			sessID: {
				Session:     domain.Session{ID: sessID, AgentID: agentID, Code: "s501q", Adapter: "claude-code", LastSeenAt: now},
				AgentName:   "worker",
				AgentType:   "claude-code",
				MachineID:   10,
				MachineName: "devbox",
				OwnerUserID: ownerID,
			},
		}}
		svc := newTestService(stubTxManager{}, lot1aStores(orchRepo), machines, sessions, &recordingEventBus{}, &stubClock{now: now})
		store := &handoffGuardObsStore{
			around: domain.GestureSurroundings{
				Asked: []domain.GestureActor{{
					Asked:   domain.RecordedActor{Agent: agentID, Session: sessID},
					Session: sessID,
					Account: ownerID,
					Lineage: 3,
					Hold:    domain.SeatHold{CrewID: crewID, Seat: "desk"},
				}},
			},
			works: map[int64]domain.CrewWork{
				crewID: {
					CrewID:      crewID,
					StructureID: 4,
					Version:     2,
					Mode:        mode,
					Choices:     []domain.LevelModelChoice{{Tool: "claude-code", ModelID: "claude-sonnet-5-5", LevelRank: domain.MaxRank}},
					Situation: domain.CrewSituation{
						CrewID:   crewID,
						Owner:    ownerID,
						Sessions: []domain.CrewSession{{Seat: "desk", Lineage: 3, Level: domain.CognitiveLevelExpert}},
						Plan: domain.StructurePlan{
							Seats: []domain.Seat{{
								Key:    "desk",
								Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelStandard},
							}},
						},
					},
				},
			},
		}
		obs := shared.NewGestureObserver(stubTxManager{}, store, &stubClock{now: now}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		svc.SetGestureObserver(obs)
		return svc, store
	}

	actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: agentID, SessionID: sessID, MachineID: 10, MachineName: "devbox"}
	input := RequestHandoffInput{Tool: "claude-code", Model: "claude-sonnet-5-5", Reason: "switch model"}

	t.Run("observe mode records 0 observations on 409 account_exhausted and 1 on retry with ConfirmExhausted", func(t *testing.T) {
		svc, store := newFixture(domain.CrewObserves)
		_, err := svc.RequestHandoff(ctx, actor, sessID, input)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != domain.CodeAccountExhausted {
			t.Fatalf("expected 409 account_exhausted, got %v", err)
		}
		if len(store.recorded) != 0 {
			t.Fatalf("expected 0 recorded observations on 409, got %d", len(store.recorded))
		}

		inConfirm := input
		inConfirm.ConfirmExhausted = true
		if _, err := svc.RequestHandoff(ctx, actor, sessID, inConfirm); err != nil {
			t.Fatalf("retry with ConfirmExhausted=true failed: %v", err)
		}
		if len(store.recorded) != 1 {
			t.Fatalf("expected 1 recorded observation after ConfirmExhausted=true, got %d", len(store.recorded))
		}
	})
}
