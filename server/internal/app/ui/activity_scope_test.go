package ui

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

type activityScopeStubRepo struct {
	uiports.UIOverviewViewsRepository
	lastUserID int64
	lastFilter uiports.UIActivityFilter
}

func (r *activityScopeStubRepo) ListActivity(_ context.Context, userID int64, filter uiports.UIActivityFilter) ([]uiports.UIActivityEntry, error) {
	r.lastUserID = userID
	r.lastFilter = filter
	return nil, nil
}

func TestListActivitySetsIncludeServerEntriesFromAdminReadRule(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := &activityScopeStubRepo{}
	svc := NewService(Stores{OverviewViews: repo}, nil, "test")

	regular := domain.Actor{Kind: domain.ActorOperator, UserID: 10, PlatformAdmin: false}
	if _, err := svc.ListActivity(ctx, regular, uiports.UIActivityFilter{IncludeServerEntries: true}); err != nil {
		t.Fatalf("ListActivity(regular): %v", err)
	}
	if repo.lastUserID != 10 || repo.lastFilter.IncludeServerEntries {
		t.Fatalf("regular user got userID=%d includeServer=%v, want 10, false", repo.lastUserID, repo.lastFilter.IncludeServerEntries)
	}

	admin := domain.Actor{Kind: domain.ActorOperator, UserID: 20, PlatformAdmin: true}
	if _, err := svc.ListActivity(ctx, admin, uiports.UIActivityFilter{}); err != nil {
		t.Fatalf("ListActivity(admin): %v", err)
	}
	if repo.lastUserID != 20 || !repo.lastFilter.IncludeServerEntries {
		t.Fatalf("admin got userID=%d includeServer=%v, want 20, true", repo.lastUserID, repo.lastFilter.IncludeServerEntries)
	}
}
