package app

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type blockSnapshotStubRepo struct {
	ports.ContentRepository
	rows   []ports.BlockVersionSnapshot
	called bool
}

func (r *blockSnapshotStubRepo) ListBlockVersionSnapshots(_ context.Context, _ []int64) ([]ports.BlockVersionSnapshot, error) {
	r.called = true
	return r.rows, nil
}

func TestListBlockVersionSnapshots(t *testing.T) {
	t.Parallel()
	repo := &blockSnapshotStubRepo{
		rows: []ports.BlockVersionSnapshot{
			{BlockID: 11, Version: 2},
			{BlockID: 11, Version: 1},
			{BlockID: 12, Version: 2},
		},
	}
	svc := NewContentService(nil, repo, nil, nil, domain.SecretKeyRing{})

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
