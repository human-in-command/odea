package domain

import (
	"errors"
	"testing"
	"time"
)

func TestDecideEndedSessionThreadDeparture(t *testing.T) {
	predID := int64(10)
	otherID := int64(99)
	cases := []struct {
		name  string
		input EndedSessionThreadContext
		want  SessionDepartureOutcome
	}{
		{
			name: "no remaining participants skips removal",
			input: EndedSessionThreadContext{
				SessionID: predID, AgentID: 1, HandedOver: true,
			},
			want: SessionDepartureOutcome{Action: SessionDepartureSkip},
		},
		{
			name: "normal session without handoff announces departure and rights",
			input: EndedSessionThreadContext{
				SessionID: predID, AgentID: 1, LineageID: 5, HandedOver: false,
				CreatedBy: 1, CreatedSession: &predID, MandateSession: &predID,
				Remaining: []SessionThreadPresence{{SessionID: 20, AgentID: 2, LineageID: 6, Active: true}},
			},
			want: SessionDepartureOutcome{
				Action: SessionDepartureAnnounce, CoversCreator: true, CoversMandate: true,
			},
		},
		{
			name: "direct handoff successor active in thread suppresses departure and inherits creator and mandate",
			input: EndedSessionThreadContext{
				SessionID: predID, AgentID: 1, LineageID: 5, HandedOver: true,
				CreatedBy: 1, CreatedSession: &predID, MandateSession: &predID,
				Remaining: []SessionThreadPresence{
					{SessionID: otherID, AgentID: 2, LineageID: 9, Active: true},
					{SessionID: 20, AgentID: 1, LineageID: 5, Active: true, DirectSuccessor: true},
				},
			},
			want: SessionDepartureOutcome{
				Action:                     SessionDepartureSilentSuperseded,
				SuccessorSessionID:         20,
				SuccessorAgentID:           1,
				TransferCreatorToSuccessor: true,
				TransferMandateToSuccessor: true,
			},
		},
		{
			name: "cross-agent handoff successor already owns rights suppresses departure cleanly",
			input: EndedSessionThreadContext{
				SessionID: predID, AgentID: 1, LineageID: 0, HandedOver: true,
				CreatedBy: 2, CreatedSession: &otherID, MandateSession: &otherID,
				Remaining: []SessionThreadPresence{
					{SessionID: 20, AgentID: 2, LineageID: 0, Active: true, DirectSuccessor: true},
				},
			},
			want: SessionDepartureOutcome{
				Action:             SessionDepartureSilentSuperseded,
				SuccessorSessionID: 20,
				SuccessorAgentID:   2,
			},
		},
		{
			name: "chained handoff relay in same lineage picks latest active relay",
			input: EndedSessionThreadContext{
				SessionID: predID, AgentID: 1, LineageID: 5, HandedOver: true,
				CreatedBy: 1, CreatedSession: &predID,
				Remaining: []SessionThreadPresence{
					{SessionID: 20, AgentID: 1, LineageID: 5, Active: true, DirectSuccessor: true},
					{SessionID: 30, AgentID: 1, LineageID: 5, Active: true},
				},
			},
			want: SessionDepartureOutcome{
				Action:                     SessionDepartureSilentSuperseded,
				SuccessorSessionID:         30,
				SuccessorAgentID:           1,
				TransferCreatorToSuccessor: true,
			},
		},
		{
			name: "ended non-hibernated successor does not silence departure",
			input: EndedSessionThreadContext{
				SessionID: predID, AgentID: 1, LineageID: 5, HandedOver: true,
				Remaining: []SessionThreadPresence{
					{SessionID: 20, AgentID: 1, LineageID: 5, Active: false, DirectSuccessor: true},
				},
			},
			want: SessionDepartureOutcome{Action: SessionDepartureAnnounce},
		},
		{
			name: "current relay ending while older predecessor remains announces departure",
			input: EndedSessionThreadContext{
				SessionID: 20, AgentID: 1, LineageID: 5, HandedOver: false,
				Remaining: []SessionThreadPresence{
					{SessionID: predID, AgentID: 1, LineageID: 5, Active: true},
				},
			},
			want: SessionDepartureOutcome{Action: SessionDepartureAnnounce},
		},
		{
			name: "handed over session whose successor is absent from thread announces departure",
			input: EndedSessionThreadContext{
				SessionID: predID, AgentID: 1, LineageID: 5, HandedOver: true,
				Remaining: []SessionThreadPresence{
					{SessionID: otherID, AgentID: 2, LineageID: 9, Active: true},
				},
			},
			want: SessionDepartureOutcome{Action: SessionDepartureAnnounce},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DecideEndedSessionThreadDeparture(tc.input)
			if got != tc.want {
				t.Fatalf("DecideEndedSessionThreadDeparture = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCollectAndFindSupersededThreadParticipant(t *testing.T) {
	endedAt := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	sess20, sess30, sess40 := int64(20), int64(30), int64(40)

	t.Run("follows chain to live successor in thread", func(t *testing.T) {
		links := map[int64]SessionDetail{
			10: {Session: Session{ID: 20, EndedAt: &endedAt}},
			20: {Session: Session{ID: 30}},
		}
		chain, err := CollectHandoffSuccessorChain(10, func(sessionID int64) (SessionDetail, bool, error) {
			detail, ok := links[sessionID]
			return detail, ok, nil
		})
		if err != nil || len(chain) != 2 {
			t.Fatalf("chain = (%+v, %v), want 2 entries", chain, err)
		}
		parts := []ThreadParticipant{
			{ID: 1, SessionID: &sess20},
			{ID: 2, SessionID: &sess30},
		}
		got, ok := FindSupersededThreadParticipant(10, chain, parts)
		if !ok || got.ID != 2 {
			t.Fatalf("FindSupersededThreadParticipant = (%+v, %v), want ID 2", got, ok)
		}
	})

	t.Run("hibernated successor counts as present", func(t *testing.T) {
		chain := []SessionDetail{{Session: Session{ID: 20, EndedAt: &endedAt}, Hibernated: true}}
		parts := []ThreadParticipant{{ID: 7, SessionID: &sess20}}
		got, ok := FindSupersededThreadParticipant(10, chain, parts)
		if !ok || got.ID != 7 {
			t.Fatalf("hibernated successor = (%+v, %v), want ID 7", got, ok)
		}
	})

	t.Run("ended non-hibernated or absent successor returns false", func(t *testing.T) {
		chain := []SessionDetail{
			{Session: Session{ID: 20, EndedAt: &endedAt}},
			{Session: Session{ID: 40}},
		}
		parts := []ThreadParticipant{{ID: 1, SessionID: &sess20}, {ID: 2, SessionID: &sess30}}
		if got, ok := FindSupersededThreadParticipant(10, chain, parts); ok {
			t.Fatalf("unexpected match %+v", got)
		}
		parts = append(parts, ThreadParticipant{ID: 3, SessionID: &sess40})
		if got, ok := FindSupersededThreadParticipant(10, chain, parts); !ok || got.ID != 3 {
			t.Fatalf("want ID 3 when sess40 present, got (%+v, %v)", got, ok)
		}
	})

	t.Run("guards cycles and propagates lookup error", func(t *testing.T) {
		cyclic, err := CollectHandoffSuccessorChain(10, func(sessionID int64) (SessionDetail, bool, error) {
			if sessionID == 10 {
				return SessionDetail{Session: Session{ID: 20}}, true, nil
			}
			return SessionDetail{Session: Session{ID: 10}}, true, nil
		})
		if err != nil || len(cyclic) != 1 || cyclic[0].ID != 20 {
			t.Fatalf("cyclic chain = (%+v, %v), want [20]", cyclic, err)
		}
		boom := errors.New("lookup failed")
		if _, err := CollectHandoffSuccessorChain(10, func(int64) (SessionDetail, bool, error) {
			return SessionDetail{}, false, boom
		}); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
	})
}
