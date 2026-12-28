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

func TestRequeuedBlockStatusReadsLegacyKey(t *testing.T) {
	t.Parallel()
	redo, legacy, kept := "to_redo", "a_refaire", "kept"
	for _, in := range []*string{&redo, &legacy} {
		if got := requeuedBlockStatus(in); got == nil || *got != "to_review" {
			t.Fatalf("status %q must be requeued, got %v", *in, got)
		}
	}
	if got := requeuedBlockStatus(&kept); got != &kept {
		t.Fatalf("a kept block must keep its status, got %v", got)
	}
	if got := requeuedBlockStatus(nil); got != nil {
		t.Fatalf("nil must stay nil, got %v", got)
	}
}

func TestCheckProposalAcceptableOrder(t *testing.T) {
	t.Parallel()
	archived := time.Now()
	target := contentports.ProposalAcceptTarget{BlockOwner: 3, State: "open", BlockVersion: 2, VersionBase: 2}
	session := domain.Actor{Kind: domain.ActorSession}
	if err := checkProposalAcceptable(session, 4, target); !isRefusalStatus(err, 403) {
		t.Fatalf("a non-owner session must be refused, got %v", err)
	}
	if err := checkProposalAcceptable(session, 3, target); err != nil {
		t.Fatalf("the owner must be accepted, got %v", err)
	}
	target.State = "accepted"
	if err := checkProposalAcceptable(domain.Actor{Kind: domain.ActorOperator}, 9, target); !isRefusalStatus(err, 409) {
		t.Fatalf("a closed proposal must conflict, got %v", err)
	}
	target.State, target.BlockArchive = "open", &archived
	if err := checkProposalAcceptable(domain.Actor{Kind: domain.ActorOperator}, 9, target); !isRefusalStatus(err, 409) {
		t.Fatalf("an archived block must conflict, got %v", err)
	}
}

func TestPlanCorrectionEditAndArchive(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	old, redo := "old", "to_redo"
	st := contentports.BlockCorrectionState{Type: string(domain.BlockTypeText), Content: &old, Status: &redo}
	run := correctionRun{operation: "edit", now: now, humanAgentID: 7}
	text := "new\r\ntext"
	plan, err := planCorrection(st, run, &text, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.newContent == nil || *plan.newContent != "new\ntext" || plan.newStatus == nil || *plan.newStatus != "to_review" {
		t.Fatalf("unexpected edit plan: %+v", plan)
	}
	empty := " "
	if _, err := planCorrection(st, run, &empty, nil); !isRefusalStatus(err, 400) && !isRefusalStatus(err, 422) {
		t.Fatalf("an empty content must be refused, got %v", err)
	}
	run.operation = "archive"
	plan, err = planCorrection(st, run, &text, nil)
	if err != nil || plan.newArchAt == nil || *plan.newArchBy != 7 || plan.content != nil {
		t.Fatalf("unexpected archive plan: %+v (err=%v)", plan, err)
	}
}

func isRefusalStatus(err error, status int) bool {
	var ref *domain.Refusal
	return errors.As(err, &ref) && ref.Status == status
}

type blockStatusStubTx struct{}

func (blockStatusStubTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (blockStatusStubTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

type blockStatusStubRepo struct {
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.BlockCoreRepository
	contentports.DeckReadRepository
	contentports.DeckThreadPolicyRepository
	thread         domain.ThreadSummary
	block          domain.Block
	deck           domain.Deck
	originHasGuest bool
	updated        bool
}

type verdictLifecycleStub struct {
	contentports.DeckLifecycleRepository
}

func (verdictLifecycleStub) LockDeckVersion(context.Context, int64) (contentports.DeckVersion, error) {
	return contentports.DeckVersion{State: domain.DeckStateReady, Round: 1}, nil
}

func (r *blockStatusStubRepo) GetThreadSummary(_ context.Context, _ int64) (domain.ThreadSummary, error) {
	return r.thread, nil
}

func (r *blockStatusStubRepo) IsUserThreadMember(_ context.Context, _, _ int64) (bool, error) {
	return true, nil
}

func (r *blockStatusStubRepo) EnsureHumanAgent(_ context.Context, _ int64, _ string, _ time.Time) (int64, error) {
	return 77, nil
}

func (r *blockStatusStubRepo) GetBlock(_ context.Context, _, _ int64) (domain.Block, error) {
	return r.block, nil
}

func (r *blockStatusStubRepo) GetDeck(_ context.Context, _, _ int64, _ bool) (domain.Deck, error) {
	return r.deck, nil
}

func (r *blockStatusStubRepo) GetThreadDeckPolicy(_ context.Context, threadID int64, _ time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{ID: threadID, HasActiveGateway: r.originHasGuest}, nil
}

func (r *blockStatusStubRepo) UpdateBlockStatus(_ context.Context, _, _ int64, _ *string, _ int, _ int64, _ *int64, _ time.Time) (domain.Block, error) {
	r.updated = true
	return r.block, nil
}

func TestSetBlockStatusAttachedGuards(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "bob"}
	kept := "kept"
	choices := []domain.DeckChoice{{Key: "kept", Label: "Kept"}}

	t.Run("read-only attached deck refuses verdict with 403 without updating", func(t *testing.T) {
		t.Parallel()
		repo := &blockStatusStubRepo{
			thread: domain.ThreadSummary{ID: 10, State: "open"},
			block:  domain.Block{ID: 3, DeckID: 5, Type: "text", Version: 1, Choices: choices},
			deck:   domain.Deck{ID: 5, ThreadID: 20, OriginThreadID: 20, IsOrigin: false, AccessMode: domain.DeckAccessModeRead},
		}
		svc := NewService(blockStatusStubTx{}, Stores{
			Threads:            repo,
			ThreadAgents:       repo,
			Blocks:             repo,
			Decks:              repo,
			DeckLifecycle:      verdictLifecycleStub{},
			DeckThreadPolicies: repo,
		}, nil, clk, domain.SecretKeyRing{})
		_, _, err := svc.SetBlockStatus(context.Background(), op, 10, 3, SetBlockStatusInput{Status: &kept, Version: 1})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 403 || ref.Code != "deck_readonly" || repo.updated {
			t.Fatalf("expected 403 deck_readonly without update, got err=%v updated=%v", err, repo.updated)
		}
	})

	t.Run("edit-attached deck with active origin gateway refuses verdict with 403", func(t *testing.T) {
		t.Parallel()
		repo := &blockStatusStubRepo{
			thread:         domain.ThreadSummary{ID: 10, State: "open"},
			block:          domain.Block{ID: 3, DeckID: 5, Type: "text", Version: 1, Choices: choices},
			deck:           domain.Deck{ID: 5, ThreadID: 20, OriginThreadID: 20, IsOrigin: false, AccessMode: domain.DeckAccessModeEdit},
			originHasGuest: true,
		}
		svc := NewService(blockStatusStubTx{}, Stores{
			Threads:            repo,
			ThreadAgents:       repo,
			Blocks:             repo,
			Decks:              repo,
			DeckLifecycle:      verdictLifecycleStub{},
			DeckThreadPolicies: repo,
		}, nil, clk, domain.SecretKeyRing{})
		_, _, err := svc.SetBlockStatus(context.Background(), op, 10, 3, SetBlockStatusInput{Status: &kept, Version: 1})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 403 || ref.Code != "origin_has_guest" || repo.updated {
			t.Fatalf("expected 403 origin_has_guest without update, got err=%v updated=%v", err, repo.updated)
		}
	})

	t.Run("origin deck allows verdict", func(t *testing.T) {
		t.Parallel()
		repo := &blockStatusStubRepo{
			thread: domain.ThreadSummary{ID: 10, State: "open"},
			block:  domain.Block{ID: 3, DeckID: 5, Type: "text", Version: 1, Choices: choices},
			deck:   domain.Deck{ID: 5, ThreadID: 10, OriginThreadID: 10, IsOrigin: true, AccessMode: domain.DeckAccessModeEdit},
		}
		svc := NewService(blockStatusStubTx{}, Stores{
			Threads:            repo,
			ThreadAgents:       repo,
			Blocks:             repo,
			Decks:              repo,
			DeckLifecycle:      verdictLifecycleStub{},
			DeckThreadPolicies: repo,
		}, nil, clk, domain.SecretKeyRing{})
		_, _, err := svc.SetBlockStatus(context.Background(), op, 10, 3, SetBlockStatusInput{Status: &kept, Version: 1})
		if err != nil || !repo.updated {
			t.Fatalf("expected verdict to succeed on origin deck, got err=%v updated=%v", err, repo.updated)
		}
	})
}
