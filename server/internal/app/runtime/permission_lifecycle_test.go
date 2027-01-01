package runtime

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// A batch reports sessions in any order: rows are locked in ascending id order so two batches never
// lock them in opposite orders, while answers keep the reported order (issue #2191).
func TestFollowConnectorActivityLocksSessionsInAscendingIDOrder(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	since := now.Add(-2 * time.Minute)
	repo := &stubWaitRepo{}
	svc := NewService(stubTxManager{}, waitStores(repo), nil, nil, &recordingEventBus{}, &stubClock{now: now}, quietNeighbours{}, quietNeighbours{})
	reported := []int64{30, 10, 20, 10}
	work := make([]*connectorActivityWork, len(reported))
	for i, id := range reported {
		work[i] = &connectorActivityWork{
			it: ConnectorActivityInput{
				SessionID:  id,
				State:      "waiting",
				Detail:     "permission prompt",
				Since:      &since,
				Permission: &ConnectorActivityPermission{Tool: "Bash", Description: "remove a build directory"},
			},
			normState: "waiting",
		}
	}
	if _, _, err := svc.followConnectorActivityPermissionsInTx(context.Background(), work, now); err != nil {
		t.Fatalf("follow permissions: %v", err)
	}
	if got, want := repo.lockedSessions, []int64{10, 20, 30}; !reflect.DeepEqual(got, want) {
		t.Errorf("locked sessions = %v, want %v (ascending id order, once each)", got, want)
	}
	if got, want := repo.followedSessions, reported; !reflect.DeepEqual(got, want) {
		t.Errorf("followed sessions = %v, want %v (reported order)", got, want)
	}
}

func TestFollowConnectorActivitySkipsLockWithoutWaitKey(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	repo := &stubWaitRepo{}
	svc := NewService(stubTxManager{}, waitStores(repo), nil, nil, &recordingEventBus{}, &stubClock{now: now}, quietNeighbours{}, quietNeighbours{})
	work := []*connectorActivityWork{{
		it:        ConnectorActivityInput{SessionID: 10, State: "working"},
		normState: "working",
	}}
	if _, _, err := svc.followConnectorActivityPermissionsInTx(context.Background(), work, now); err != nil {
		t.Fatalf("follow permissions: %v", err)
	}
	if got := repo.lockedSessions; len(got) != 0 {
		t.Errorf("locked sessions = %v, want none", got)
	}
	if got, want := repo.followedSessions, []int64{10}; !reflect.DeepEqual(got, want) {
		t.Errorf("followed sessions = %v, want %v", got, want)
	}
}
