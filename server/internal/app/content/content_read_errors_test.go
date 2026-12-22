package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

var errStoreDown = errors.New("store down")

type readErrorStub struct {
	contentports.WarningRepository
	contentports.ThreadScopeRepository
	contentports.DeckReadRepository
	contentports.DeckThreadPolicyRepository
	contentports.GatewayRuntimeRepository
	contentports.RemarkReadRepository
	contentports.BlockCoreRepository
	audienceErr, threadErr, policyErr, legacyErr, deckErr, gatewaysErr, blockErr error
}

func (r *readErrorStub) GetBlockDeckAudience(context.Context, int64, int64) (string, error) {
	return "human", r.audienceErr
}

func (r *readErrorStub) GetBlockDetail(context.Context, int64, int64) (domain.Block, error) {
	return domain.Block{DeckID: 5}, r.blockErr
}

func (r *readErrorStub) GetThreadSummary(_ context.Context, id int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{ID: id}, r.threadErr
}

func (r *readErrorStub) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *readErrorStub) ListDecks(context.Context, int64, bool, int) ([]domain.Deck, error) {
	return []domain.Deck{{ID: 5, ThreadID: 10}}, nil
}

func (r *readErrorStub) GetDeck(context.Context, int64, int64, bool) (domain.Deck, error) {
	return domain.Deck{ID: 5, ThreadID: 10}, r.deckErr
}

func (r *readErrorStub) GetDeckForRound(context.Context, int64, int64, bool, int) (domain.Deck, []domain.DeckRoundSummary, error) {
	return domain.Deck{}, nil, r.deckErr
}

func (r *readErrorStub) GetThreadDeckPolicy(context.Context, int64, time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{}, r.policyErr
}

func (r *readErrorStub) ResolveLegacyDocumentDeckID(context.Context, int64) (int64, error) {
	return 0, r.legacyErr
}

func (r *readErrorStub) ListGateways(context.Context, int64) ([]domain.GatewayRecord, error) {
	return nil, r.gatewaysErr
}

func (r *readErrorStub) ListOpenHumanDeckRemarks(context.Context, int64, int64, []int64) ([]domain.BlockRemark, error) {
	return nil, nil
}

func newReadErrorService(r *readErrorStub) *Service {
	return NewService(nil, Stores{
		Warnings:           r,
		Threads:            r,
		Decks:              r,
		DeckThreadPolicies: r,
		GatewayRuntime:     r,
		RemarkReads:        r,
		Blocks:             r,
	}, nil, ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)), domain.SecretKeyRing{})
}

func assertUnavailable(t *testing.T, err error) {
	t.Helper()
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 503 || !errors.Is(err, errStoreDown) {
		t.Fatalf("err = %v, want a 503 refusal wrapping the store failure", err)
	}
}

func TestContentFailedReadsRefuse(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	cases := map[string]struct {
		stub readErrorStub
		call func(*Service) error
	}{
		"block deck audience": {readErrorStub{audienceErr: errStoreDown}, func(s *Service) error {
			_, err := s.IsBlockInHumanDeck(ctx, op, 10, 20)
			return err
		}},
		"block detail fallback": {readErrorStub{audienceErr: domain.ErrNotFound, blockErr: errStoreDown}, func(s *Service) error {
			_, err := s.IsBlockInHumanDeck(ctx, op, 10, 20)
			return err
		}},
		"deck list policy": {readErrorStub{policyErr: errStoreDown}, func(s *Service) error {
			_, err := s.ListDecks(ctx, op, 10, false, 10)
			return err
		}},
		"single deck policy": {readErrorStub{policyErr: errStoreDown}, func(s *Service) error {
			return s.enrichDeckForActor(ctx, op, 10, &domain.Deck{ID: 5, ThreadID: 10})
		}},
		"legacy deck id": {readErrorStub{deckErr: domain.ErrNotFound, legacyErr: errStoreDown}, func(s *Service) error {
			_, err := s.getDeckResolvingLegacy(ctx, 10, 5, false)
			return err
		}},
		"legacy deck id for a round": {readErrorStub{deckErr: domain.ErrNotFound, legacyErr: errStoreDown}, func(s *Service) error {
			_, _, err := s.GetDeckForRound(ctx, op, 10, 5, false, 1)
			return err
		}},
		"other guest names": {readErrorStub{gatewaysErr: errStoreDown}, func(s *Service) error {
			_, err := s.otherGuestNames(ctx, domain.GatewayRecord{ID: 1, ThreadID: 10})
			return err
		}},
		"gateway check of the remarks": {readErrorStub{policyErr: errStoreDown}, func(s *Service) error {
			_, err := s.LoadOpenHumanDeckRemarks(ctx, 5, 10, []int64{1}, nil)
			return err
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assertUnavailable(t, tc.call(newReadErrorService(&tc.stub)))
		})
	}
}

func TestContentAbsentRowsAreNotFailures(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	svc := newReadErrorService(&readErrorStub{audienceErr: domain.ErrNotFound, blockErr: domain.ErrNotFound, policyErr: domain.ErrNotFound})
	human, err := svc.IsBlockInHumanDeck(ctx, op, 10, 20)
	if human || err != nil {
		t.Fatalf("IsBlockInHumanDeck = %v, %v, want false, nil", human, err)
	}
	if err := svc.enrichDeckForActor(ctx, op, 10, &domain.Deck{ID: 5, ThreadID: 10}); err != nil {
		t.Fatalf("enrichDeckForActor = %v, want nil", err)
	}
}
