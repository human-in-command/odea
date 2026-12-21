package messaging

import (
	"context"
	"reflect"
	"testing"

	messagingports "odea/server/internal/ports/messaging"
)

type stubThreadActivityRepo struct {
	testAllMessagingPorts
	openSessions  []messagingports.OpenActivitySessionRow
	edges         []messagingports.SpawnActionEdgeRow
	nodes         []messagingports.RelevantThreadNodeRow
	visibleIDs    []int64
	edgesCalled   bool
	visibleCalled bool
}

func (s *stubThreadActivityRepo) ListOpenActivitySessions(context.Context, int64) ([]messagingports.OpenActivitySessionRow, error) {
	return s.openSessions, nil
}
func (s *stubThreadActivityRepo) ListSpawnActionEdges(context.Context, []int64) ([]messagingports.SpawnActionEdgeRow, error) {
	s.edgesCalled = true
	return s.edges, nil
}
func (s *stubThreadActivityRepo) ListRelevantThreadNodes(context.Context, []int64, []int64, []int64) ([]messagingports.RelevantThreadNodeRow, error) {
	return s.nodes, nil
}
func (s *stubThreadActivityRepo) FilterVisibleOpenThreads(context.Context, []int64, bool, int64) ([]int64, error) {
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
	svc := newTestService(nil, repo, nil, nil, nil)

	if got, err := svc.ListSpawnActionEdges(ctx, nil); err != nil || got != nil || repo.edgesCalled {
		t.Fatalf("empty session IDs should short-circuit: got=%v err=%v called=%v", got, err, repo.edgesCalled)
	}
	if got, err := svc.FilterVisibleOpenThreads(ctx, nil, false, 1); err != nil || got != nil || repo.visibleCalled {
		t.Fatalf("empty thread IDs should short-circuit: got=%v err=%v called=%v", got, err, repo.visibleCalled)
	}
	if got, err := svc.ListOpenActivitySessions(ctx, 1); err != nil || len(got) != 1 || got[0].ID != 10 {
		t.Fatalf("ListOpenActivitySessions = %+v, %v", got, err)
	}
	if got, err := svc.ListSpawnActionEdges(ctx, []int64{10}); err != nil || len(got) != 1 || !repo.edgesCalled {
		t.Fatalf("ListSpawnActionEdges = %+v, %v", got, err)
	}
	if got, err := svc.ListRelevantThreadNodes(ctx, []int64{5}, []int64{10}, []int64{2}); err != nil || len(got) != 1 {
		t.Fatalf("ListRelevantThreadNodes = %+v, %v", got, err)
	}
	if got, err := svc.FilterVisibleOpenThreads(ctx, []int64{5}, true, 1); err != nil || !reflect.DeepEqual(got, []int64{5}) {
		t.Fatalf("FilterVisibleOpenThreads = %v, %v", got, err)
	}
}
