package messaging

import (
	"context"
	"reflect"
	"testing"

	messagingports "odea/server/internal/ports/messaging"
)

type stubThreadActivityRepo struct {
	openSessions  []messagingports.OpenActivitySessionRow
	edges         []messagingports.SpawnActionEdgeRow
	nodes         []messagingports.RelevantThreadNodeRow
	visibleIDs    []int64
	visibleCalled bool
}

func (s *stubThreadActivityRepo) LoadThreadActivity(context.Context, int64, []int64) (messagingports.ThreadActivity, error) {
	return messagingports.ThreadActivity{Sessions: s.openSessions, Edges: s.edges, Nodes: s.nodes}, nil
}
func (s *stubThreadActivityRepo) FilterVisibleOpenThreads(context.Context, []int64, int64) ([]int64, error) {
	s.visibleCalled = true
	return s.visibleIDs, nil
}

func TestThreadActivityDelegationsParity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := &stubThreadActivityRepo{
		openSessions: []messagingports.OpenActivitySessionRow{{ID: 10, AgentID: 2, Code: "abcde"}},
		edges:        []messagingports.SpawnActionEdgeRow{{}},
		nodes:        []messagingports.RelevantThreadNodeRow{{ThreadID: 5}},
		visibleIDs:   []int64{5},
	}
	svc := NewService(nil, Stores{ThreadActivity: repo}, nil, nil, nil)

	if got, err := svc.FilterVisibleOpenThreads(ctx, nil, 1); err != nil || got != nil || repo.visibleCalled {
		t.Fatalf("empty thread IDs should short-circuit: got=%v err=%v called=%v", got, err, repo.visibleCalled)
	}
	got, err := svc.LoadThreadActivity(ctx, 1, []int64{5})
	if err != nil || len(got.Sessions) != 1 || got.Sessions[0].ID != 10 || len(got.Edges) != 1 || len(got.Nodes) != 1 {
		t.Fatalf("LoadThreadActivity = %+v, %v", got, err)
	}
	if got, err := svc.FilterVisibleOpenThreads(ctx, []int64{5}, 1); err != nil || !reflect.DeepEqual(got, []int64{5}) {
		t.Fatalf("FilterVisibleOpenThreads = %v, %v", got, err)
	}
}
