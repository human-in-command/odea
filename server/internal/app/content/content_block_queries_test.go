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

type blockSnapshotStubRepo struct {
	contentports.ThreadScopeRepository
	contentports.BlockCoreRepository
	rows     []contentports.BlockVersionSnapshot
	versions []domain.BlockVersion
	view     domain.Block
	viewErr  error
	detail   domain.Block
	called   bool
}

func (r *blockSnapshotStubRepo) ListBlockVersionSnapshots(_ context.Context, _ []int64) ([]contentports.BlockVersionSnapshot, error) {
	r.called = true
	return r.rows, nil
}

func (r *blockSnapshotStubRepo) ListBlockVersions(_ context.Context, _ int64) ([]domain.BlockVersion, error) {
	return r.versions, nil
}

func (r *blockSnapshotStubRepo) GetBlockView(_ context.Context, _, _ int64) (domain.Block, error) {
	if r.viewErr != nil {
		return domain.Block{}, r.viewErr
	}
	return r.view, nil
}

func (r *blockSnapshotStubRepo) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{ID: threadID, Subject: "Test"}, nil
}

func (r *blockSnapshotStubRepo) IsUserThreadMember(_ context.Context, _, _ int64) (bool, error) {
	return true, nil
}

func (r *blockSnapshotStubRepo) GetBlockDetail(_ context.Context, _, _ int64) (domain.Block, error) {
	return r.detail, nil
}

func TestListBlockVersionSnapshots(t *testing.T) {
	t.Parallel()
	repo := &blockSnapshotStubRepo{
		rows: []contentports.BlockVersionSnapshot{
			{BlockID: 11, Version: 2},
			{BlockID: 11, Version: 1},
			{BlockID: 12, Version: 2},
		},
	}
	svc := NewService(nil, Stores{BlockReads: repo}, nil, nil, domain.SecretKeyRing{})

	empty, err := svc.ListBlockVersionSnapshots(context.Background(), nil)
	if err != nil || empty != nil || repo.called {
		t.Fatalf("expected nil without repo call for empty input, got %v (called=%v, err=%v)", empty, repo.called, err)
	}

	grouped, err := svc.ListBlockVersionSnapshots(context.Background(), []int64{11, 12})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(grouped[11]) != 2 || len(grouped[12]) != 1 {
		t.Fatalf("unexpected grouping: %+v", grouped)
	}
}

func TestListBlockVersionsAndGetBlockView(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &blockSnapshotStubRepo{
		versions: []domain.BlockVersion{{Version: 2, Operation: "edit", At: now}},
		view:     domain.Block{ID: 55, DeckID: 9, Type: "text"},
		detail: domain.Block{
			ID:          55,
			Author:      domain.ActorIdentity{AgentID: 3, Name: "writer"},
			HasContents: true,
		},
	}
	svc := NewService(nil, Stores{Threads: repo, Blocks: repo, BlockReads: repo}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})

	versions, err := svc.ListBlockVersions(context.Background(), 55)
	if err != nil || len(versions) != 1 || versions[0].Version != 2 {
		t.Fatalf("unexpected versions: %+v (err=%v)", versions, err)
	}

	got, err := svc.GetBlockView(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 55)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Author.Name != "writer" || !got.HasContents {
		t.Fatalf("expected detail fields merged, got %+v", got)
	}

	repo.viewErr = domain.ErrNotFound
	_, err = svc.GetBlockView(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 55)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 404 {
		t.Fatalf("expected 404 refusal, got %v", err)
	}
}
