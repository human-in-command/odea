package ui

import (
	"context"
	"testing"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type breadcrumbsUIRepo struct {
	uiports.UIVisibilityRepository
	rows []uiports.UIBreadcrumbRow
	got  uiports.UIBreadcrumbQuery
}

func (s *breadcrumbsUIRepo) ListBreadcrumbs(_ context.Context, q uiports.UIBreadcrumbQuery) ([]uiports.UIBreadcrumbRow, error) {
	s.got = q
	return s.rows, nil
}

func TestListBreadcrumbsPagesAndAddressesCaller(t *testing.T) {
	name, machine := "ann", "box"
	at := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	repo := &breadcrumbsUIRepo{rows: []uiports.UIBreadcrumbRow{
		{ID: 1, Kind: domain.BreadcrumbKind("a"), Line: "one", CreatedAt: at, FromName: &name, FromMachine: &machine},
		{ID: 2, Kind: domain.BreadcrumbKind("a"), Line: "two", CreatedAt: at},
		{ID: 3, Kind: domain.BreadcrumbKind("a"), Line: "three", CreatedAt: at},
	}}
	h := NewHandler(Deps{UI: uiapp.NewService(uiapp.Stores{Visibility: repo}, ports.NewFakeClock(at), "test")})

	page, err := h.listBreadcrumbs(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 5, SessionID: 6}, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !repo.got.ForSession || repo.got.AgentID != 5 || repo.got.SessionID != 6 || repo.got.Limit != 2 {
		t.Fatalf("query = %+v, want a session query with limit 2", repo.got)
	}
	if len(page.Items) != 2 || !page.HasMore || page.NextCursor == nil || *page.NextCursor != 2 {
		t.Fatalf("page = %+v, want 2 items, more, cursor 2", page)
	}
	if page.Items[0].From == nil || *page.Items[0].From != "ann@box" || page.Items[1].From != nil {
		t.Fatalf("from handles = %v / %v", page.Items[0].From, page.Items[1].From)
	}

	if _, err = h.listBreadcrumbs(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 9}, 4, 10); err != nil {
		t.Fatal(err)
	}
	if repo.got.ForSession || repo.got.UserID != 9 || repo.got.AfterID != 4 {
		t.Fatalf("operator query = %+v", repo.got)
	}
}
