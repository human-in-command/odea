package session

import (
	"context"
	"errors"
	"testing"
	"time"

	sessionports "odea/server/internal/ports/session"
)

type sessionPulseActivityStubRepo struct {
	sessionPulseStubRepo
	activityRows []sessionports.PulseSessionActivityRow
	activityErr  error
	gotUserID    int64
	gotSessIDs   []int64
	gotWindow    time.Time
}

func (r *sessionPulseActivityStubRepo) ListPulseSessionActivity(_ context.Context, userID int64, openSessionIDs []int64, windowStart time.Time) ([]sessionports.PulseSessionActivityRow, error) {
	r.gotUserID = userID
	r.gotSessIDs = append([]int64(nil), openSessionIDs...)
	r.gotWindow = windowStart
	if r.activityErr != nil {
		return nil, r.activityErr
	}
	return r.activityRows, nil
}

func TestListPulseSessionActivityGuardsAndDelegation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)

	t.Run("skips repo when userID <= 0 or openSessionIDs empty", func(t *testing.T) {
		t.Parallel()
		repo := &sessionPulseActivityStubRepo{}
		svc := NewService(nil, Stores{Pulse: repo}, nil, nil, "test")

		rows, err := svc.ListPulseSessionActivity(context.Background(), 0, []int64{10}, now)
		if err != nil || rows != nil || repo.gotUserID != 0 {
			t.Fatalf("expected nil/no-call for userID=0, got rows=%v err=%v", rows, err)
		}
		rows, err = svc.ListPulseSessionActivity(context.Background(), 5, nil, now)
		if err != nil || rows != nil || repo.gotUserID != 0 {
			t.Fatalf("expected nil/no-call for empty sessions, got rows=%v err=%v", rows, err)
		}
	})

	t.Run("returns nil when repo does not implement optional interface", func(t *testing.T) {
		t.Parallel()
		svc := NewService(nil, Stores{Pulse: &sessionPulseStubRepo{}}, nil, nil, "test")
		rows, err := svc.ListPulseSessionActivity(context.Background(), 5, []int64{10}, now)
		if err != nil || rows != nil {
			t.Fatalf("got rows=%v err=%v, want nil, nil", rows, err)
		}
	})

	t.Run("delegates and propagates errors", func(t *testing.T) {
		t.Parallel()
		wantRow := sessionports.PulseSessionActivityRow{SessionID: 10, OpenThreads: 2, ActiveOpenThreads: 1}
		repo := &sessionPulseActivityStubRepo{activityRows: []sessionports.PulseSessionActivityRow{wantRow}}
		svc := NewService(nil, Stores{Pulse: repo}, nil, nil, "test")

		rows, err := svc.ListPulseSessionActivity(context.Background(), 7, []int64{10, 11}, now.Add(-time.Hour))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.gotUserID != 7 || len(repo.gotSessIDs) != 2 || !repo.gotWindow.Equal(now.Add(-time.Hour)) {
			t.Fatalf("unexpected args forwarded: user=%d sess=%v win=%v", repo.gotUserID, repo.gotSessIDs, repo.gotWindow)
		}
		if len(rows) != 1 || rows[0] != wantRow {
			t.Fatalf("got %+v, want [%+v]", rows, wantRow)
		}

		repo.activityErr = errors.New("boom")
		if _, err := svc.ListPulseSessionActivity(context.Background(), 7, []int64{10}, now); err == nil {
			t.Fatal("expected error to propagate")
		}
	})
}
