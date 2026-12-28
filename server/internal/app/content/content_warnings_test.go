package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type warningsStubRepo struct {
	contentports.WarningRepository
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.BreadcrumbRepository
	audience       string
	audienceErr    error
	proposer       contentports.ProposalProposer
	proposerErr    error
	breadcrumbLine string
}

func (r *warningsStubRepo) GetBlockDeckAudience(_ context.Context, _, _ int64) (string, error) {
	return r.audience, r.audienceErr
}

func (r *warningsStubRepo) GetProposalProposer(_ context.Context, _, _ int64) (contentports.ProposalProposer, error) {
	return r.proposer, r.proposerErr
}

func (r *warningsStubRepo) IsUserThreadMember(_ context.Context, _, _ int64) (bool, error) {
	return true, nil
}

func (r *warningsStubRepo) EnsureHumanAgent(_ context.Context, _ int64, _ string, _ time.Time) (int64, error) {
	return 1, nil
}

func (r *warningsStubRepo) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	owner := int64(1)
	return domain.ThreadSummary{ID: threadID, Subject: "Test", OwnerUserID: &owner}, nil
}

func (r *warningsStubRepo) GetAgentName(_ context.Context, _ int64) (string, error) {
	return "agent-one", nil
}

func (r *warningsStubRepo) ListAgentThreadSessions(_ context.Context, _, _ int64) ([]*int64, error) {
	return []*int64{nil}, nil
}

func (r *warningsStubRepo) InsertDeckBreadcrumb(_ context.Context, _ int64, _ *int64, _ int64, _ int64, line string, _ time.Time) (int64, error) {
	r.breadcrumbLine = line
	return 1, nil
}

func newWarningsTestService(repo *warningsStubRepo) *Service {
	return NewService(nil, Stores{
		Warnings:     repo,
		Threads:      repo,
		ThreadAgents: repo,
		Breadcrumbs:  repo,
	}, nil, ports.NewFakeClock(time.Now().UTC()), domain.SecretKeyRing{})
}

func TestIsBlockInHumanDeck(t *testing.T) {
	t.Parallel()
	repo := &warningsStubRepo{audience: " Human "}
	svc := newWarningsTestService(repo)
	if human, err := svc.IsBlockInHumanDeck(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 20); !human || err != nil {
		t.Fatal("expected true for human audience")
	}
	repo.audience = "agents"
	if human, err := svc.IsBlockInHumanDeck(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 20); human || err != nil {
		t.Fatal("expected false for agents audience")
	}
}

func TestWarnProposalAuthor(t *testing.T) {
	t.Parallel()
	repo := &warningsStubRepo{
		proposer: contentports.ProposalProposer{ByAgent: 42, BlockID: 77},
	}
	svc := newWarningsTestService(repo)
	woken, err := svc.WarnProposalAuthor(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 33, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(woken) != 1 || woken[0] != "agent-one" {
		t.Fatalf("unexpected woken list: %v", woken)
	}
	if repo.breadcrumbLine == "" {
		t.Fatal("expected breadcrumb line to be recorded")
	}
}
