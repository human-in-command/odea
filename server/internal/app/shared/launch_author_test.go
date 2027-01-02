package shared

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestALaunchIsJudgedByWhoSendsIt(t *testing.T) {
	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 5}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	listed := []domain.PlanParticipant{{Party: domain.PlanPartyOwnerAgents, Entry: domain.PlanParticipantPresent}}
	for name, tc := range map[string]struct {
		actor     domain.Actor
		mode      domain.CrewMode
		listed    []domain.PlanParticipant
		seat      domain.SeatKey
		opens     bool
		isRefused bool
	}{
		"not foreseen":                      {actor: machine, mode: domain.CrewBlocks, isRefused: true},
		"not foreseen, a seat is named":     {actor: machine, mode: domain.CrewBlocks, seat: "desk", isRefused: true},
		"foreseen":                          {actor: machine, mode: domain.CrewBlocks, listed: listed},
		"not foreseen, the crew only looks": {actor: machine, mode: domain.CrewObserves},
		"in a new thread":                   {actor: machine, mode: domain.CrewBlocks, opens: true},
		"the owner, from the screen":        {actor: owner, mode: domain.CrewBlocks},
	} {
		t.Run(name, func(t *testing.T) {
			store := observationsOfOneCrew()
			work := store.works[40]
			work.Mode, work.Situation.Plan.Threads[0].Participants = tc.mode, tc.listed
			store.works[40] = work
			thread := int64(9)
			if tc.opens {
				store.around, thread = domain.GestureSurroundings{}, 0
			}
			service := NewGestureObserver(directTx{}, store, fixedClock{}, slog.New(slog.DiscardHandler))
			origin := domain.CrewThreadOrigin{}
			if !tc.opens {
				origin = domain.CrewThreadOrigin{ThreadID: 9, CrewID: 40, Key: "daily", End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever}}
			}
			service.SetCrewThreads(fakeCrewThreads{origin: origin})
			asked := domain.AskGesture(domain.StructureGestureLaunchSession, thread, tc.actor)
			asked.Seat, asked.OpensThread = tc.seat, tc.opens
			isMade, err := MakeGesture(context.Background(), service, domain.KeptGesture{Asker: tc.actor, Call: domain.KeptCallLaunchSession}, asked,
				func(ctx context.Context, _ domain.Actor, asked domain.AskedGesture) (bool, error) {
					if err := service.ObserveGesture(ctx, asked); err != nil {
						return false, err
					}
					return true, nil
				})
			if !tc.isRefused {
				if err != nil || !isMade {
					t.Fatalf("made %v, %v", isMade, err)
				}
				return
			}
			var refusal *domain.Refusal
			if !errors.As(err, &refusal) || !errors.Is(err, domain.ErrConflict) || refusal.Code != apiv3.CodeStructureRefuses || isMade {
				t.Fatalf("made %v, %v, want a refusal", isMade, err)
			}
			if !strings.Contains(refusal.WhatToDo, "the Odea screen") || !strings.Contains(refusal.WhatToDo, "an agent session") {
				t.Errorf("what to do = %q", refusal.WhatToDo)
			}
		})
	}
}
