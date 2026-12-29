package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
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

type senderIdentities struct{}

func (senderIdentities) ListAgentIdentityRows(context.Context, []int64) ([]httpx.AgentIdentityRaw, error) {
	return []httpx.AgentIdentityRaw{
		{AgentID: 10, Name: "scribe", Machine: "desk", AgentType: "claude-code", Handle: "scribe@desk", OwnerUserID: 1},
		{AgentID: 99, Name: "builder", Machine: "bench", AgentType: "claude-code", Handle: "builder@bench", OwnerUserID: 2},
	}, nil
}

func (senderIdentities) ResolvePublicAgentNames(context.Context, []int64, map[int64]int64) map[int64]domain.PublicAgentName {
	return map[int64]domain.PublicAgentName{99: {Name: "robin-helper", Source: "display_name"}}
}

func (senderIdentities) ListSessionRuntimeRows(context.Context, []int64) ([]httpx.SessionRuntimeRaw, error) {
	return nil, nil
}

func (senderIdentities) ListSessionListRows(context.Context, []int64) ([]httpx.SessionListRaw, error) {
	return nil, nil
}

func (senderIdentities) ResolveThreadAgentIDsByRefs(context.Context, int64, []string, []string) []int64 {
	return nil
}

func TestBreadcrumbsNameSendersAsTheReaderDoes(t *testing.T) {
	own, foreign := int64(10), int64(99)
	ownName, ownMachine, name, machine := "scribe", "desk", "builder", "bench"
	sentAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	repo := &breadcrumbsUIRepo{rows: []uiports.UIBreadcrumbRow{
		{ID: 1, Line: "builder@bench#k3f9a left thread #4", CreatedAt: sentAt, FromAgentID: &foreign, FromName: &name, FromMachine: &machine},
		{ID: 2, Line: "scribe@desk left thread #4", CreatedAt: sentAt, FromAgentID: &own, FromName: &ownName, FromMachine: &ownMachine},
	}}
	handler := NewHandler(Deps{
		UI:    uiapp.NewService(uiapp.Stores{Visibility: repo}, ports.NewFakeClock(sentAt), "test"),
		Reads: &httpx.ReadModel{Messaging: senderIdentities{}},
	})

	for _, reader := range []domain.Actor{
		{Kind: domain.ActorOperator, UserID: 1},
		{Kind: domain.ActorSession, UserID: 1, AgentID: 10, SessionID: 6},
	} {
		page, err := handler.listBreadcrumbs(context.Background(), reader, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		if got := page.Items[0]; got.From == nil || *got.From != "robin-helper" || got.Line != "robin-helper left thread #4" {
			t.Errorf("sender: from %v, line %q", *got.From, got.Line)
		}
		if got := page.Items[1]; got.From == nil || *got.From != "scribe@desk" || got.Line != "scribe@desk left thread #4" {
			t.Errorf("own sender changed: from %v, line %q", *got.From, got.Line)
		}
	}
}
