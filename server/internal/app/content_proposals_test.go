package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type proposalsStubRepo struct {
	ports.ContentRepository
	detail      ports.ProposalDetailRecord
	detailErr   error
	rejectTgt   ports.ProposalDecisionTarget
	withdrawTgt ports.ProposalDecisionTarget
	rejected    bool
	withdrawn   bool
}

func (r *proposalsStubRepo) GetProposalDetail(_ context.Context, _, _ int64) (ports.ProposalDetailRecord, error) {
	if r.detailErr != nil {
		return ports.ProposalDetailRecord{}, r.detailErr
	}
	return r.detail, nil
}

func (r *proposalsStubRepo) GetProposalForReject(_ context.Context, _, _ int64) (ports.ProposalDecisionTarget, error) {
	return r.rejectTgt, nil
}

func (r *proposalsStubRepo) RejectBlockProposal(_ context.Context, _, _ int64, _ *int64, _ time.Time, _ *string) error {
	r.rejected = true
	return nil
}

func (r *proposalsStubRepo) GetProposalForWithdraw(_ context.Context, _, _ int64) (ports.ProposalDecisionTarget, error) {
	return r.withdrawTgt, nil
}

func (r *proposalsStubRepo) WithdrawBlockProposal(_ context.Context, _, _ int64, _ *int64, _ time.Time) error {
	r.withdrawn = true
	return nil
}

func TestGetProposalDetailVisibility(t *testing.T) {
	t.Parallel()
	repo := &proposalsStubRepo{
		detail: ports.ProposalDetailRecord{Proposal: domain.BlockProposal{ID: 9, ThreadID: 20}},
	}
	svc := NewContentService(nil, repo, nil, nil, domain.SecretKeyRing{})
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
		rejectTgt:   ports.ProposalDecisionTarget{State: domain.ProposalStateOpen, OwnerAgent: 42},
		withdrawTgt: ports.ProposalDecisionTarget{State: domain.ProposalStateOpen, ByAgent: 7},
	}
	svc := NewContentService(nil, repo, nil, clk, domain.SecretKeyRing{})

	err := svc.RejectBlockProposal(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 7}, 10, 9, 7, nil, nil)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 403 {
		t.Fatalf("expected 403 for non-owner session reject, got %v", err)
	}
	if err := svc.RejectBlockProposal(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 42}, 10, 9, 42, nil, nil); err != nil || !repo.rejected {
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
