package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

type purgeStore struct {
	ports.PresenceStore
	ports.KVStore
	purged int64
	err    error
	calls  int
}

func (p *purgeStore) SweepExpired(context.Context) (int64, error) {
	p.calls++
	return p.purged, p.err
}

// stoppingFreshnessRepo ends the tick at its first sweep task after the purge.
type stoppingFreshnessRepo struct {
	workerports.ThreadFreshnessRepository
	err error
}

func (r stoppingFreshnessRepo) ListThreadsDueForColdClose(context.Context, time.Time) ([]workerports.FreshnessThread, error) {
	return nil, r.err
}

func TestSweeperTickPurgesExpiredStateAndGoesOnAfterAFailure(t *testing.T) {
	errNextTask := errors.New("next task reached")
	for _, tc := range []struct {
		name    string
		store   *purgeStore
		wantLog string
	}{
		{"purge succeeds", &purgeStore{purged: 3}, `msg="sweeper purged expired volatile state" count=3`},
		{"purge fails", &purgeStore{err: errors.New("purge refused")}, `msg="sweeper failed to purge expired volatile state" error="purge refused"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			stores := Stores{
				Locks:           &lockStubWorkerRepo{acquired: true},
				ThreadFreshness: stoppingFreshnessRepo{err: errNextTask},
			}
			svc := newTestService(nil, stores, nil, tc.store, nil, slog.New(slog.NewTextHandler(&buf, nil)), Config{})

			_, err := svc.RunSweeperTick(context.Background())

			if !errors.Is(err, errNextTask) {
				t.Fatalf("RunSweeperTick() error = %v, want the next task's error", err)
			}
			if tc.store.calls != 1 {
				t.Fatalf("purge calls = %d, want 1", tc.store.calls)
			}
			if !strings.Contains(buf.String(), tc.wantLog) {
				t.Fatalf("log misses %q:\n%s", tc.wantLog, buf.String())
			}
		})
	}
}
