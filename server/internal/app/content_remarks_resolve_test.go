package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type remarkResolveStubRepo struct {
	ports.ContentRepository
	target   ports.RemarkResolutionTarget
	resolved bool
	reopened bool
}

func (r *remarkResolveStubRepo) GetRemarkForResolution(_ context.Context, _, _ int64) (ports.RemarkResolutionTarget, error) {
	return r.target, nil
}

func (r *remarkResolveStubRepo) ResolveBlockRemark(_ context.Context, _ int64, _ string, _ time.Time) error {
	r.resolved = true
	return nil
}

func (r *remarkResolveStubRepo) ReopenBlockRemark(_ context.Context, _ int64) error {
	r.reopened = true
	return nil
}

func TestResolveRemark(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)

	t.Run("non-author non-owner session is forbidden", func(t *testing.T) {
		t.Parallel()
		repo := &remarkResolveStubRepo{
			target: ports.RemarkResolutionTarget{
				Remark:    domain.BlockRemark{ID: 3, ByAgent: 5},
				DeckOwner: 6,
			},
		}
		svc := NewContentService(nil, repo, nil, clk, domain.SecretKeyRing{})
		_, _, err := svc.ResolveRemark(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 9}, 9, "other", 10, 3, true)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 403 {
			t.Fatalf("expected 403 refusal, got %v", err)
		}
	})

	t.Run("resolve, idempotent resolve, and reopen", func(t *testing.T) {
		t.Parallel()
		repo := &remarkResolveStubRepo{
			target: ports.RemarkResolutionTarget{
				Remark:    domain.BlockRemark{ID: 3, ByAgent: 5},
				DeckOwner: 6,
			},
		}
		svc := NewContentService(nil, repo, nil, clk, domain.SecretKeyRing{})
		rm, already, err := svc.ResolveRemark(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 1, "operator", 10, 3, true)
		if err != nil || already || !repo.resolved || rm.ResolvedAt == nil || rm.ResolvedBy != "operator" {
			t.Fatalf("unexpected resolve result: rm=%+v already=%v err=%v", rm, already, err)
		}

		repo.resolved = false
		repo.target.Remark.ResolvedAt = rm.ResolvedAt
		repo.target.Remark.ResolvedBy = rm.ResolvedBy
		_, already2, err := svc.ResolveRemark(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 1, "operator", 10, 3, true)
		if err != nil || !already2 || repo.resolved {
			t.Fatalf("expected idempotent already=true, got already=%v resolved=%v err=%v", already2, repo.resolved, err)
		}

		rm3, already3, err := svc.ResolveRemark(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 1, "operator", 10, 3, false)
		if err != nil || already3 || !repo.reopened || rm3.ResolvedAt != nil || rm3.ResolvedBy != "" {
			t.Fatalf("unexpected reopen result: rm=%+v already=%v err=%v", rm3, already3, err)
		}
	})
}
