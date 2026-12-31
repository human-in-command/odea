package handoff

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
)

type batchedReadsHandoffReturnStub struct {
	handoffports.HandoffReturnRepository
	returns    map[int64]time.Time
	batchCalls int
	gotIDs     []int64
}

func (r *batchedReadsHandoffReturnStub) ListHandoffReturnTimestamps(_ context.Context, ids []int64) (map[int64]time.Time, error) {
	r.batchCalls++
	r.gotIDs = ids
	return r.returns, nil
}

// One batched read gives the return status of every done handoff, and only of the done
// ones (#1435): the old per-handoff path made two reads for each.
func TestListHandoffReturnStatusesBatchesDoneHandoffs(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	doneAt := now.Add(-time.Hour)
	returnedAt := now.Add(-30 * time.Minute)
	repo := &batchedReadsHandoffReturnStub{returns: map[int64]time.Time{1: returnedAt}}
	svc := NewService(nil, Stores{HandoffReturns: repo}, nil, nil, nil, ports.NewFakeClock(now), nil)

	handoffs := []domain.Handoff{
		{ID: 1, State: domain.HandoffStateDone, DoneAt: &doneAt},
		{ID: 2, State: domain.HandoffStateDone, DoneAt: &doneAt},
		{ID: 3, State: domain.HandoffStateLaunch},
	}
	got, err := svc.ListHandoffReturnStatuses(context.Background(), handoffs, 0)
	if err != nil {
		t.Fatalf("ListHandoffReturnStatuses: %v", err)
	}
	if repo.batchCalls != 1 || len(repo.gotIDs) != 2 {
		t.Fatalf("batch reads = %d for ids %v, want 1 read for the 2 done handoffs", repo.batchCalls, repo.gotIDs)
	}
	if st := got[1]; st == nil || st.State != domain.HandoffReturnReturned || st.ReturnedAt == nil || !st.ReturnedAt.Equal(returnedAt) {
		t.Fatalf("handoff 1 status = %+v, want returned at %v", st, returnedAt)
	}
	if st := got[2]; st == nil || st.State == domain.HandoffReturnReturned {
		t.Fatalf("handoff 2 status = %+v, want expected or silent", st)
	}
	if _, ok := got[3]; ok {
		t.Fatalf("handoff 3 is not done, got a status: %+v", got[3])
	}

	repo.batchCalls = 0
	if got, err := svc.ListHandoffReturnStatuses(context.Background(), handoffs[2:], 0); err != nil || len(got) != 0 || repo.batchCalls != 0 {
		t.Fatalf("no done handoff: got %+v, err %v, %d reads, want none", got, err, repo.batchCalls)
	}
}
