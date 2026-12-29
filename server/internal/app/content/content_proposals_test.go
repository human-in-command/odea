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

type proposalsStubTx struct{}

func (tx proposalsStubTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (tx proposalsStubTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

type proposalsStubRepo struct {
	contentports.ThreadAgentRepository
	contentports.DeckThreadPolicyRepository
	contentports.ProposalRepository
	contentports.ProposalAcceptRepository
	contentports.BlockPanelRepository
	detail         contentports.ProposalDetailRecord
	detailErr      error
	rejectTgt      contentports.ProposalDecisionTarget
	withdrawTgt    contentports.ProposalDecisionTarget
	acceptLock     contentports.LockedBlockDeck
	acceptTgt      contentports.ProposalAcceptTarget
	originHasGuest bool
	rejected       bool
	withdrawn      bool
	accepted       bool
}

func (r *proposalsStubRepo) GetAgentOwnerUserID(_ context.Context, _ int64) (int64, error) {
	return 1, nil
}

func (r *proposalsStubRepo) GetThreadDeckPolicy(_ context.Context, threadID int64, _ time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{ID: threadID, HasActiveGateway: r.originHasGuest}, nil
}

func (r *proposalsStubRepo) GetProposalDetail(_ context.Context, _, _ int64) (contentports.ProposalDetailRecord, error) {
	if r.detailErr != nil {
		return contentports.ProposalDetailRecord{}, r.detailErr
	}
	return r.detail, nil
}

func (r *proposalsStubRepo) GetProposalForReject(_ context.Context, _, _ int64) (contentports.ProposalDecisionTarget, error) {
	return r.rejectTgt, nil
}

func (r *proposalsStubRepo) RejectBlockProposal(_ context.Context, _, _ int64, _ *int64, _ time.Time, _ *string) error {
	r.rejected = true
	return nil
}

func (r *proposalsStubRepo) GetProposalForWithdraw(_ context.Context, _, _ int64) (contentports.ProposalDecisionTarget, error) {
	return r.withdrawTgt, nil
}

func (r *proposalsStubRepo) WithdrawBlockProposal(_ context.Context, _, _ int64, _ *int64, _ time.Time) error {
	r.withdrawn = true
	return nil
}

func (r *proposalsStubRepo) LockProposalDeck(_ context.Context, _, _ int64) (contentports.LockedBlockDeck, error) {
	return r.acceptLock, nil
}

func (r *proposalsStubRepo) LoadProposalAcceptTarget(_ context.Context, _ int64) (contentports.ProposalAcceptTarget, error) {
	return r.acceptTgt, nil
}

func (r *proposalsStubRepo) ApplyAcceptedProposalToBlock(_ context.Context, _ contentports.AcceptedBlockWrite) error {
	r.accepted = true
	return nil
}

func (r *proposalsStubRepo) InsertAcceptedProposalVersion(_ context.Context, _ contentports.AcceptedBlockWrite, _ contentports.ProposalAcceptTarget, _ int64) error {
	return nil
}

func (r *proposalsStubRepo) LockBlockPanel(_ context.Context, _ int64) (contentports.BlockPanel, error) {
	return contentports.BlockPanel{}, domain.ErrNotFound
}

func (r *proposalsStubRepo) MarkProposalAccepted(_ context.Context, _ int64, _ contentports.AcceptedBlockWrite) error {
	return nil
}

func TestGetProposalDetailVisibility(t *testing.T) {
	t.Parallel()
	repo := &proposalsStubRepo{
		detail: contentports.ProposalDetailRecord{Proposal: domain.BlockProposal{ID: 9, ThreadID: 20}},
	}
	svc := NewService(nil, Stores{
		Threads:            personalThreads{ownerUserID: 1},
		ThreadAgents:       repo,
		DeckThreadPolicies: repo,
		Proposals:          repo,
		ProposalAccepts:    repo,
		BlockPanels:        repo, PanelClaims: unclaimedPanels{},
	}, nil, nil, domain.SecretKeyRing{})
	svc.SetThreadReadChecker(func(_ context.Context, _ domain.Actor, tid int64) (bool, error) {
		return tid == 10, nil
	})
	_, err := svc.GetProposalDetail(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 1}, 10, 9)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 404 {
		t.Fatalf("expected 404 for unreadable origin thread, got %v", err)
	}

	got, err := svc.GetProposalDetail(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 1}, 20, 9)
	if err != nil || got.Proposal.ID != 9 {
		t.Fatalf("expected proposal 9 on readable thread, got %+v (err=%v)", got, err)
	}
}

func TestRejectAndWithdrawBlockProposal(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	repo := &proposalsStubRepo{
		rejectTgt: contentports.ProposalDecisionTarget{
			State:      domain.ProposalStateOpen,
			OwnerAgent: 42,
			ThreadID:   10,
			Deck:       contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true, AccessMode: domain.DeckAccessModeEdit, OwnerAgent: 42},
		},
		withdrawTgt: contentports.ProposalDecisionTarget{State: domain.ProposalStateOpen, ByAgent: 7},
	}
	svc := NewService(nil, Stores{
		Threads:            personalThreads{ownerUserID: 1},
		ThreadAgents:       repo,
		DeckThreadPolicies: repo,
		Proposals:          repo,
		ProposalAccepts:    repo,
		BlockPanels:        repo, PanelClaims: unclaimedPanels{},
	}, nil, clk, domain.SecretKeyRing{})

	_, err := svc.RejectBlockProposal(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 7, UserID: 1}, 10, 9, 7, nil, nil)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 403 {
		t.Fatalf("expected 403 for non-owner session reject, got %v", err)
	}
	if _, err := svc.RejectBlockProposal(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 42, UserID: 1}, 10, 9, 42, nil, nil); err != nil || !repo.rejected {
		t.Fatalf("expected owner reject to succeed, err=%v rejected=%v", err, repo.rejected)
	}

	err = svc.WithdrawBlockProposal(context.Background(), 10, 9, 42, nil)
	if !errors.As(err, &ref) || ref.Status != 403 {
		t.Fatalf("expected 403 for non-author withdraw, got %v", err)
	}
	if err := svc.WithdrawBlockProposal(context.Background(), 10, 9, 7, nil); err != nil || !repo.withdrawn {
		t.Fatalf("expected author withdraw to succeed, err=%v withdrawn=%v", err, repo.withdrawn)
	}
}

func TestProposalScopeAndAccessModeGuards(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	t.Run("reject from unreadable origin thread returns 404 without mutating", func(t *testing.T) {
		t.Parallel()
		repo := &proposalsStubRepo{
			rejectTgt: contentports.ProposalDecisionTarget{
				State:      domain.ProposalStateOpen,
				OwnerAgent: 42,
				ThreadID:   99,
				Deck:       contentports.LockedBlockDeck{DeckID: 5, OriginID: 99, IsOrigin: false, AccessMode: domain.DeckAccessModeRead, OwnerAgent: 42},
			},
		}
		svc := NewService(proposalsStubTx{}, Stores{
			Threads:            personalThreads{ownerUserID: 1},
			ThreadAgents:       repo,
			DeckThreadPolicies: repo,
			Proposals:          repo,
			ProposalAccepts:    repo,
			BlockPanels:        repo, PanelClaims: unclaimedPanels{},
		}, nil, clk, domain.SecretKeyRing{})
		svc.SetThreadReadChecker(func(_ context.Context, _ domain.Actor, tid int64) (bool, error) {
			return tid == 10, nil
		})
		_, err := svc.RejectBlockProposal(context.Background(), op, 10, 9, 1, nil, nil)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 404 || repo.rejected {
			t.Fatalf("expected 404 without mutation, got err=%v rejected=%v", err, repo.rejected)
		}
	})

	t.Run("reject on read-only attached deck returns 403 without mutating", func(t *testing.T) {
		t.Parallel()
		repo := &proposalsStubRepo{
			rejectTgt: contentports.ProposalDecisionTarget{
				State:      domain.ProposalStateOpen,
				OwnerAgent: 42,
				ThreadID:   10,
				Deck:       contentports.LockedBlockDeck{DeckID: 5, OriginID: 20, IsOrigin: false, AccessMode: domain.DeckAccessModeRead, OwnerAgent: 42},
			},
		}
		svc := NewService(proposalsStubTx{}, Stores{
			Threads:            personalThreads{ownerUserID: 1},
			ThreadAgents:       repo,
			DeckThreadPolicies: repo,
			Proposals:          repo,
			ProposalAccepts:    repo,
			BlockPanels:        repo, PanelClaims: unclaimedPanels{},
		}, nil, clk, domain.SecretKeyRing{})
		svc.SetThreadReadChecker(func(_ context.Context, _ domain.Actor, tid int64) (bool, error) {
			return tid == 10, nil
		})
		_, err := svc.RejectBlockProposal(context.Background(), op, 10, 9, 1, nil, nil)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 403 || ref.Code != "deck_readonly" || repo.rejected {
			t.Fatalf("expected 403 deck_readonly without mutation, got err=%v rejected=%v", err, repo.rejected)
		}
	})

	t.Run("accept from unreadable origin thread returns 404 even on read-only deck", func(t *testing.T) {
		t.Parallel()
		txt := "secret edit"
		repo := &proposalsStubRepo{
			acceptLock: contentports.LockedBlockDeck{DeckID: 5, OriginID: 99, IsOrigin: false, AccessMode: domain.DeckAccessModeRead, OwnerAgent: 42},
			acceptTgt: contentports.ProposalAcceptTarget{
				BlockID:      7,
				ThreadID:     99,
				Operation:    "edit",
				Content:      &txt,
				VersionBase:  1,
				State:        "open",
				BlockOwner:   42,
				BlockType:    "text",
				BlockVersion: 1,
			},
		}
		svc := NewService(proposalsStubTx{}, Stores{
			Threads:            personalThreads{ownerUserID: 1},
			ThreadAgents:       repo,
			DeckThreadPolicies: repo,
			Proposals:          repo,
			ProposalAccepts:    repo,
			BlockPanels:        repo, PanelClaims: unclaimedPanels{},
		}, nil, clk, domain.SecretKeyRing{})
		svc.SetThreadReadChecker(func(_ context.Context, _ domain.Actor, tid int64) (bool, error) {
			return tid == 10, nil
		})
		_, _, err := svc.AcceptProposal(context.Background(), op, 10, 9, 1, nil)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 404 || repo.accepted {
			t.Fatalf("expected 404 without mutation, got err=%v accepted=%v", err, repo.accepted)
		}
	})

	t.Run("accept from readable thread on read-only deck returns 403", func(t *testing.T) {
		t.Parallel()
		txt := "edit"
		repo := &proposalsStubRepo{
			acceptLock: contentports.LockedBlockDeck{DeckID: 5, OriginID: 20, IsOrigin: false, AccessMode: domain.DeckAccessModeRead, OwnerAgent: 42},
			acceptTgt: contentports.ProposalAcceptTarget{
				BlockID:      7,
				ThreadID:     10,
				Operation:    "edit",
				Content:      &txt,
				VersionBase:  1,
				State:        "open",
				BlockOwner:   42,
				BlockType:    "text",
				BlockVersion: 1,
			},
		}
		svc := NewService(proposalsStubTx{}, Stores{
			Threads:            personalThreads{ownerUserID: 1},
			ThreadAgents:       repo,
			DeckThreadPolicies: repo,
			Proposals:          repo,
			ProposalAccepts:    repo,
			BlockPanels:        repo, PanelClaims: unclaimedPanels{},
		}, nil, clk, domain.SecretKeyRing{})
		svc.SetThreadReadChecker(func(_ context.Context, _ domain.Actor, tid int64) (bool, error) {
			return tid == 10, nil
		})
		_, _, err := svc.AcceptProposal(context.Background(), op, 10, 9, 1, nil)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 403 || ref.Code != "deck_readonly" || repo.accepted {
			t.Fatalf("expected 403 deck_readonly without mutation, got err=%v accepted=%v", err, repo.accepted)
		}
	})
}
