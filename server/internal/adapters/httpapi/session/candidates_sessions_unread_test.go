package session

import (
	"context"
	"testing"
	"time"

	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

// The sessions of the candidates are placed in their space like the agents: when the
// project index cannot be read, they are hidden under a space filter and the answer
// names project_index.
func TestCandidateSessionsUnreadableWhenSpacesFail(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	svc := sessionapp.NewService(nil, sessionapp.Stores{Candidates: &candidateSessionsStub{
		rows: []sessionports.CandidateOpenSessionRow{
			{ID: 11, Code: "cand1", AgentName: "a", MachineName: "m", AgentType: "claude"},
		},
	}}, nil, nil, "test")
	h := NewHandler(Deps{Sessions: svc, LoadSessionSpaces: func(context.Context, int64, []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
		return map[int64]domain.SpaceSet{11: {Unreadable: true}}, []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex}
	}})
	sessions, unread := h.buildCandidateSessionItems(context.Background(), 1, 0, now)
	if len(unread) != 1 || unread[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", unread)
	}
	if len(sessions) != 1 {
		t.Fatalf("sessions = %d, want 1", len(sessions))
	}
	set := sessions[0].SpaceSet()
	if !set.Unreadable {
		t.Fatalf("candidate session spaces = %+v, want Unreadable", set)
	}
	if domain.SpaceSetVisible(set, "work") {
		t.Fatal("an unreadable candidate session is shown under the work filter")
	}
}
