package launch

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	launchports "odea/server/internal/ports/launch"
)

var errUnread = errors.New("store down")

type unreadStores struct {
	launchports.AuthzRepository
	launchports.SpawnActionRepository
	sharedActionRepository
	sharedQuotaArbitrationRepository
	launchports.SessionStore
	livenessStore
	err error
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

func (f *unreadStores) GetSessionByID(context.Context, int64) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, f.err
}

func (f *unreadStores) GetActionOwnership(context.Context, int64) (int64, int64, error) {
	return 0, 0, f.err
}

func (f *unreadStores) ListQuotasByOwner(context.Context, int64) ([]domain.QuotaWindow, error) {
	return nil, f.err
}

func unreadService(f *unreadStores) *Service {
	return &Service{
		stores: Stores{
			Authz: f, SpawnActions: f, Actions: f, Quotas: f,
		},
		accounts:  toolaccounts.NewService(nil, toolaccounts.Stores{Actions: f, Quotas: f}, nil, f, nil, &stubClock{}),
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
		{"machine of a reported launch", func(s *Service) error {
			_, err := s.reportedMachineID(ctx, domain.Actor{}, domain.Action{Type: domain.ActionTypeSessionSpawn})
			return err
		}},
		{"reported tool accounts", func(s *Service) error {
			_, err := s.accounts.PutConnectorToolAccounts(ctx, domain.Actor{Kind: domain.ActorMachine, MachineID: 1}, nil)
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
