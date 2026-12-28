package orchestration

import (
	"context"
	"errors"
	"testing"
	"time"

	orchestrationports "odea/server/internal/ports/orchestration"

	"odea/server/internal/domain"
)

var errUnread = errors.New("store down")

type unreadStores struct {
	orchestrationports.AuthzRepository
	orchestrationports.SpawnActionRepository
	orchestrationports.HandoffCoreRepository
	orchestrationports.HandoffReturnRepository
	orchestrationports.HandoffInventoryRepository
	orchestrationports.ActionRepository
	orchestrationports.QuotaArbitrationRepository
	orchestrationports.SessionStore
	livenessStore
	err     error
	claimed bool
}

func (f *unreadStores) GetSessionLineage(context.Context, int64) ([]int64, error) {
	return nil, f.err
}

func (f *unreadStores) GetSessionTerminationState(context.Context, int64) (domain.SessionTerminationState, error) {
	return domain.SessionTerminationState{}, f.err
}

func (f *unreadStores) FindSpawnActionForSession(context.Context, int64, int64, string) (domain.Action, error) {
	return domain.Action{}, f.err
}

func (f *unreadStores) GetHandoffByID(context.Context, int64) (domain.Handoff, error) {
	return domain.Handoff{}, f.err
}

func (f *unreadStores) GetHandoffByActionID(context.Context, int64) (domain.Handoff, error) {
	return domain.Handoff{}, f.err
}

func (f *unreadStores) GetPendingEndHandoffBySession(context.Context, int64) (domain.Handoff, error) {
	return domain.Handoff{ID: 1, SessionID: 2}, nil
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

func (f *unreadStores) GetActionOwnership(context.Context, int64) (int64, int64, error) {
	return 0, 0, f.err
}

func (f *unreadStores) ListQuotasByOwner(context.Context, int64) ([]domain.QuotaWindow, error) {
	return nil, f.err
}

func (f *unreadStores) GetKV(context.Context, string) ([]byte, bool, error) {
	return nil, false, f.err
}

func unreadService(f *unreadStores) *Service {
	return &Service{
		stores: Stores{
			Authz: f, SpawnActions: f, HandoffCore: f, HandoffReturns: f,
			HandoffInventory: f, Actions: f, Quotas: f,
		},
		sessions:  f,
		ephemeral: f,
		clock:     &stubClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)},
	}
}

func TestReadFailureIsNotAnAnswer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	sess := domain.SessionDetail{Session: domain.Session{ID: 7}}
	agent := domain.Actor{Kind: domain.ActorSession, SessionID: 3}
	tests := []struct {
		name string
		call func(*Service) error
	}{
		{"not_launcher of a launch", func(s *Service) error {
			return s.checkLaunchTerminationLauncher(ctx, agent, domain.Action{ID: 1}, 9)
		}},
		{"not_launcher of a session", func(s *Service) error {
			_, _, err := s.terminationLineageRequesters(ctx, agent, sess, nil)
			return err
		}},
		{"ancestors of a session", func(s *Service) error {
			_, err := s.lineageLaunchRequesterIDs(ctx, []int64{5}, 7)
			return err
		}},
		{"termination context", func(s *Service) error {
			_, err := s.terminationContextFor(ctx, agent, sess)
			return err
		}},
		{"dead session", func(s *Service) error {
			_, err := s.isDeadSessionForTermination(ctx, sess, s.clock.Now())
			return err
		}},
		{"delivery thread", func(s *Service) error {
			_, err := s.resolveDeliveryThreadID(ctx, agent, sess, 0)
			return err
		}},
		{"attached handoff", func(s *Service) error {
			_, _, err := s.resolveAttachHandoff(ctx, domain.Action{ID: 1}, 4)
			return err
		}},
		{"attached predecessor", func(s *Service) error {
			_, _, _, err := s.attachPredecessor(ctx, domain.Handoff{SessionID: 2})
			return err
		}},
		{"permission request", func(s *Service) error {
			_, err := s.closeDuePermissionRequest(ctx, domain.PermissionRequest{State: "open"})
			return err
		}},
		{"machine of a reported launch", func(s *Service) error {
			_, err := s.reportedMachineID(ctx, domain.Actor{}, domain.Action{Type: domain.ActionTypeSessionSpawn})
			return err
		}},
		{"reported quotas", func(s *Service) error {
			_, err := s.UpsertConnectorQuotas(ctx, domain.Actor{Kind: domain.ActorMachine, MachineID: 1}, nil)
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
	done, err := svc.FinishHandoffIfIdle(context.Background(), 2)
	if done || !errors.Is(err, errUnread) || reads.claimed {
		t.Fatalf("done = %v, err = %v, claimed = %v: the pending end must stay for a retry", done, err, reads.claimed)
	}
}

func TestAutoHandoffWaitsWhenCooldownUnread(t *testing.T) {
	t.Parallel()
	s := unreadService(&unreadStores{err: errUnread})
	if onCooldown, _ := s.autoHandoffSessionCooldowns(context.Background(), 1, s.clock.Now()); !onCooldown {
		t.Fatal("an unread cooldown must hold the automatic handoff")
	}
}
