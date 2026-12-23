package session

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// A candidate agent is placed in its space from the project index. When the index cannot be
// read, the agent is hidden under a space filter and the answer says so with the project_index part.
func TestCandidateAgentsUnreadableWhenProjectIndexFails(t *testing.T) {
	h := &Handler{deps: Deps{
		Logger: slog.Default(),
		LoadProjectIndex: func(context.Context, int64) (*domain.ProjectIndex, error) {
			return nil, errors.New("db unavailable")
		},
	}}
	agents := []candidateAgentItem{{Repo: "repo-a"}}
	unread := h.attachCandidateAgentSpaces(context.Background(), 7, agents)
	if len(unread) != 1 || unread[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", unread)
	}
	if set := agents[0].SpaceSet(); !set.Unreadable {
		t.Fatalf("agent spaces = %+v, want Unreadable", set)
	}
}

func TestCandidateAgentsReadableWhenProjectIndexWorks(t *testing.T) {
	h := &Handler{deps: Deps{
		Logger: slog.Default(),
		LoadProjectIndex: func(context.Context, int64) (*domain.ProjectIndex, error) {
			return domain.NewProjectIndex(nil, nil, nil, nil), nil
		},
	}}
	agents := []candidateAgentItem{{Repo: "repo-a"}}
	if unread := h.attachCandidateAgentSpaces(context.Background(), 7, agents); unread != nil {
		t.Fatalf("unread = %v, want none", unread)
	}
	if set := agents[0].SpaceSet(); set.Unreadable {
		t.Fatalf("agent spaces = %+v, want readable", set)
	}
}
