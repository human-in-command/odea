package session

import (
	"context"
	"testing"

	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

func TestPulseEndedSessionsNamesAFailedSpaceRead(t *testing.T) {
	h := &Handler{deps: Deps{
		LoadSessionSpaces: func(context.Context, int64, []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
			return map[int64]domain.SpaceSet{11: {Unreadable: true}}, []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex}
		},
	}}
	snap := sessionapp.PulseSnapshot{
		EndedPairs:      []sessionports.PulseAgentSessionPair{{AgentID: 5, SessionID: 11}},
		EndedSessionIDs: []int64{11},
	}
	unread := sessionapp.NewUnreadParts(nil)
	h.countPulseEndedSessions(context.Background(), 7, "work", snap, unread)
	if got := unread.List(); len(got) != 1 || got[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", got)
	}
}

func TestPulseEndedSessionsWithoutFilterNameNothing(t *testing.T) {
	h := &Handler{deps: Deps{}}
	snap := sessionapp.PulseSnapshot{EndedSessionIDs: []int64{11}}
	unread := sessionapp.NewUnreadParts(nil)
	h.countPulseEndedSessions(context.Background(), 7, domain.SpaceKeyAll, snap, unread)
	if got := unread.List(); got != nil {
		t.Fatalf("unread = %v, want none", got)
	}
}
