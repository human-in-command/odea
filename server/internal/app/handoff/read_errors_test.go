package handoff

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
)

type failingPresenceEphemeral struct {
	getErr error
}

func (e *failingPresenceEphemeral) GetPresence(context.Context, int64) (*ports.SessionPresence, error) {
	return nil, e.getErr
}
func (e *failingPresenceEphemeral) GetPresences(context.Context, []int64) (map[int64]ports.SessionPresence, error) {
	return nil, e.getErr
}
func (e *failingPresenceEphemeral) UpsertPresence(context.Context, ports.SessionPresence, time.Duration) error {
	return nil
}
func (e *failingPresenceEphemeral) UpsertPresencesBatch(context.Context, []ports.SessionPresence, time.Duration) error {
	return nil
}
func (e *failingPresenceEphemeral) DeletePresence(context.Context, int64) error { return nil }
func (e *failingPresenceEphemeral) SetKV(context.Context, string, []byte, time.Duration) error {
	return nil
}
func (e *failingPresenceEphemeral) GetKV(context.Context, string) ([]byte, bool, error) {
	return nil, false, nil
}
func (e *failingPresenceEphemeral) GetAndDeleteKV(context.Context, string) ([]byte, bool, error) {
	return nil, false, nil
}

type pendingEndRepo struct {
	handoffports.HandoffReturnRepository
	waitEndsAt *time.Time
}

func (r *pendingEndRepo) GetPendingEndHandoffsBySessions(_ context.Context, sessionIDs []int64) (map[int64]domain.Handoff, error) {
	out := make(map[int64]domain.Handoff, len(sessionIDs))
	for _, sid := range sessionIDs {
		out[sid] = domain.Handoff{ID: 1, SessionID: sid, WaitEndsAt: r.waitEndsAt}
	}
	return out, nil
}

func (r *pendingEndRepo) TakePendingHandoffEnd(context.Context, int64) (bool, error) {
	return true, nil
}

type lifecycleStub struct {
	handoffports.HandoffLifecycleRepository
}

func (r *lifecycleStub) SetHandoffEnd(context.Context, int64, string, *int64) error {
	return nil
}

type sessionStoreStub struct{}

func (s *sessionStoreStub) GetSessionByID(context.Context, int64) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, domain.ErrNotFound
}

func TestFinishHandoffIfIdleWaitsWhenPresenceUnreadable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	waitSince := now.Add(-time.Minute)

	svc := &Service{
		stores:    Stores{HandoffReturns: &pendingEndRepo{waitEndsAt: &waitSince}},
		sessions:  &sessionStoreStub{},
		ephemeral: &failingPresenceEphemeral{getErr: errors.New("valkey timeout")},
		clock:     &stubClock{now: now},
	}

	done, err := svc.FinishHandoffsIfIdle(ctx, []int64{2})
	if err != nil {
		t.Fatalf("FinishHandoffsIfIdle: %v", err)
	}
	if done != 0 {
		t.Fatalf("expected done=0 (wait) when presence is unreadable, got %d", done)
	}
}

func TestFinishHandoffIfIdleEndsWhenPresenceUnreadableBeyondMax(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	waitSince := now.Add(-domain.HandoffSoftEndMax - time.Minute)

	svc := &Service{
		stores:    Stores{HandoffReturns: &pendingEndRepo{waitEndsAt: &waitSince}, Handoffs: &lifecycleStub{}},
		sessions:  &sessionStoreStub{},
		ephemeral: &failingPresenceEphemeral{getErr: errors.New("valkey timeout")},
		clock:     &stubClock{now: now},
	}

	done, err := svc.FinishHandoffsIfIdle(ctx, []int64{2})
	if err != nil {
		t.Fatalf("FinishHandoffsIfIdle: %v", err)
	}
	if done != 1 {
		t.Fatalf("expected done=1 once the soft-end wait is past its maximum, got %d", done)
	}
}

var errUnread = errors.New("store down")

type unreadStores struct {
	handoffports.HandoffCoreRepository
	handoffports.HandoffReturnRepository
	handoffports.HandoffInventoryRepository
	livenessStore
	err     error
	claimed bool
}

func (f *unreadStores) GetHandoffByID(context.Context, int64) (domain.Handoff, error) {
	return domain.Handoff{}, f.err
}

func (f *unreadStores) GetHandoffByActionID(context.Context, int64) (domain.Handoff, error) {
	return domain.Handoff{}, f.err
}

func (f *unreadStores) GetPendingEndHandoffsBySessions(_ context.Context, sessionIDs []int64) (map[int64]domain.Handoff, error) {
	out := make(map[int64]domain.Handoff, len(sessionIDs))
	for _, sid := range sessionIDs {
		out[sid] = domain.Handoff{ID: 1, SessionID: sid}
	}
	return out, nil
}

func (f *unreadStores) TakePendingHandoffEnd(context.Context, int64) (bool, error) {
	f.claimed = true
	return true, nil
}

func (f *unreadStores) GetSessionLastSpawnAction(context.Context, int64) (*domain.Action, error) {
	return nil, f.err
}

func (f *unreadStores) GetSessionByID(context.Context, int64) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, f.err
}

func (f *unreadStores) GetKV(context.Context, string) ([]byte, bool, error) {
	return nil, false, f.err
}

func unreadService(f *unreadStores) *Service {
	return &Service{
		stores:    Stores{HandoffCore: f, HandoffReturns: f, HandoffInventory: f},
		sessions:  f,
		ephemeral: f,
		clock:     &stubClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)},
	}
}

func TestAttachReadFailureIsNotAnAnswer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tests := []struct {
		name string
		call func(*Service) error
	}{
		{"attached handoff", func(s *Service) error {
			_, _, err := s.resolveAttachHandoff(ctx, domain.Action{ID: 1}, 4)
			return err
		}},
		{"attached predecessor", func(s *Service) error {
			_, _, _, err := s.attachPredecessor(ctx, domain.Handoff{SessionID: 2})
			return err
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if err := test.call(unreadService(&unreadStores{err: errUnread})); !errors.Is(err, errUnread) {
				t.Fatalf("err = %v, want the read failure", err)
			}
		})
	}
}

func TestPendingHandoffEndKeptWhenReadFails(t *testing.T) {
	t.Parallel()
	reads := &unreadStores{err: errUnread}
	svc := unreadService(reads)
	svc.ephemeral = nil
	done, err := svc.FinishHandoffsIfIdle(context.Background(), []int64{2})
	if done != 0 || !errors.Is(err, errUnread) || reads.claimed {
		t.Fatalf("done = %d, err = %v, claimed = %v: the pending end must stay for a retry", done, err, reads.claimed)
	}
}

func TestAutoHandoffWaitsWhenCooldownUnread(t *testing.T) {
	t.Parallel()
	s := unreadService(&unreadStores{err: errUnread})
	if onCooldown, _ := s.autoHandoffSessionCooldowns(context.Background(), 1, s.clock.Now()); !onCooldown {
		t.Fatal("an unread cooldown must hold the automatic handoff")
	}
}
