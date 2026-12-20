package domain

import (
	"testing"
	"time"
)

func TestEvaluateForYouHandoffCard(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	abandonedAt := now.Add(-15 * time.Minute)
	donePastGrace := now.Add(-15 * time.Minute)
	doneInGrace := now.Add(-5 * time.Minute)
	busyAfterTakeover := now.Add(-10 * time.Minute)
	busyBeforeTakeover := now.Add(-20 * time.Minute)
	inTurnTrue := true
	inTurnFalse := false

	tests := []struct {
		name string
		in   ForYouHandoffFacts
		want ForYouHandoffDecision
	}{
		{
			name: "abandoned on open session with no later handoff shows",
			in: ForYouHandoffFacts{
				State:       HandoffStateAbandoned,
				AbandonedAt: &abandonedAt,
			},
			want: ForYouHandoffDecision{Show: true, Silent: false},
		},
		{
			name: "seen abandoned handoff stays hidden",
			in: ForYouHandoffFacts{
				State:       HandoffStateAbandoned,
				Seen:        true,
				AbandonedAt: &abandonedAt,
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "abandoned without timestamp stays hidden",
			in: ForYouHandoffFacts{
				State: HandoffStateAbandoned,
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "abandoned on ended session stays hidden",
			in: ForYouHandoffFacts{
				State:        HandoffStateAbandoned,
				AbandonedAt:  &abandonedAt,
				SessionEnded: true,
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "abandoned with later succeeded handoff stays hidden",
			in: ForYouHandoffFacts{
				State:                 HandoffStateAbandoned,
				AbandonedAt:           &abandonedAt,
				LaterHandoffSucceeded: true,
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "done within return grace stays hidden",
			in: ForYouHandoffFacts{
				State:        HandoffStateDone,
				DoneAt:       &doneInGrace,
				HasSuccessor: true,
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "done past grace on open idle successor shows silent",
			in: ForYouHandoffFacts{
				State:        HandoffStateDone,
				DoneAt:       &donePastGrace,
				HasSuccessor: true,
			},
			want: ForYouHandoffDecision{Show: true, Silent: true},
		},
		{
			name: "done without successor stays hidden",
			in: ForYouHandoffFacts{
				State:        HandoffStateDone,
				DoneAt:       &donePastGrace,
				HasSuccessor: false,
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "done on ended successor stays hidden",
			in: ForYouHandoffFacts{
				State:          HandoffStateDone,
				DoneAt:         &donePastGrace,
				HasSuccessor:   true,
				SuccessorEnded: true,
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "done with durable successor work stays hidden",
			in: ForYouHandoffFacts{
				State:           HandoffStateDone,
				DoneAt:          &donePastGrace,
				HasSuccessor:    true,
				SuccessorWorked: true,
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "done with successor last busy at or after takeover stays hidden",
			in: ForYouHandoffFacts{
				State:               HandoffStateDone,
				DoneAt:              &donePastGrace,
				HasSuccessor:        true,
				SuccessorLastBusyAt: &busyAfterTakeover,
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "done with successor busy only before takeover still shows silent",
			in: ForYouHandoffFacts{
				State:               HandoffStateDone,
				DoneAt:              &donePastGrace,
				HasSuccessor:        true,
				SuccessorLastBusyAt: &busyBeforeTakeover,
			},
			want: ForYouHandoffDecision{Show: true, Silent: true},
		},
		{
			name: "done with successor currently working in turn stays hidden",
			in: ForYouHandoffFacts{
				State:        HandoffStateDone,
				DoneAt:       &donePastGrace,
				HasSuccessor: true,
				SuccessorPresence: &PresenceFacts{
					InTurn:     &inTurnTrue,
					LastSeenAt: now.Add(-10 * time.Second),
				},
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "done with successor activity working stays hidden",
			in: ForYouHandoffFacts{
				State:        HandoffStateDone,
				DoneAt:       &donePastGrace,
				HasSuccessor: true,
				SuccessorPresence: &PresenceFacts{
					InTurn:        &inTurnFalse,
					ActivityState: "working",
					ActivityAt:    &busyAfterTakeover,
					LastSeenAt:    now.Add(-10 * time.Second),
				},
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "done with successor pulse alive_busy stays hidden",
			in: ForYouHandoffFacts{
				State:               HandoffStateDone,
				DoneAt:              &donePastGrace,
				HasSuccessor:        true,
				SuccessorPulseState: "alive_busy",
			},
			want: ForYouHandoffDecision{},
		},
		{
			name: "non-terminal handoff state stays hidden",
			in: ForYouHandoffFacts{
				State: HandoffStateNote,
			},
			want: ForYouHandoffDecision{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateForYouHandoffCard(tc.in, now)
			if got != tc.want {
				t.Fatalf("EvaluateForYouHandoffCard() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
