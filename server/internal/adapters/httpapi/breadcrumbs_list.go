package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

const (
	breadcrumbsDefaultLimit = 50
	breadcrumbsMaxLimit     = 200
)

// breadcrumbResponse is one breadcrumb on the wire. Fields follow the sorted
// JSON names, the order the former map encoder used.
type breadcrumbResponse struct {
	CreatedAt string                `json:"created_at"`
	From      *string               `json:"from"`
	ID        int64                 `json:"id"`
	Kind      domain.BreadcrumbKind `json:"kind"`
	Line      string                `json:"line"`
	ThreadID  *int64                `json:"thread_id"`
}

// breadcrumbsPageResponse is a page of breadcrumbs.
type breadcrumbsPageResponse struct {
	HasMore    bool                 `json:"has_more"`
	Items      []breadcrumbResponse `json:"items"`
	NextCursor *int64               `json:"next_cursor"`
}

func (rt *Router) handleListBreadcrumbs(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, rt.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if rt.deps.UI == nil {
		httpx.WriteError(w, r, rt.deps.Logger, errors.New("database pool not configured"))
		return
	}
	afterID, err := parseBreadcrumbsAfter(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	limit, err := parseBreadcrumbsLimit(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	page, err := rt.listBreadcrumbs(r.Context(), actor, afterID, limit)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

func parseBreadcrumbsAfter(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("after"))
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Invalid 'after' cursor.",
			"Provide a non-negative integer cursor.",
			apiv3.FieldProblem{Name: "after", Problem: "must be a non-negative integer"},
		)
	}
	return v, nil
}

func parseBreadcrumbsLimit(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return breadcrumbsDefaultLimit, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Invalid 'limit' parameter.",
			"Provide a positive integer limit.",
			apiv3.FieldProblem{Name: "limit", Problem: "must be a positive integer"},
		)
	}
	return min(v, breadcrumbsMaxLimit), nil
}

// listBreadcrumbs reads up to limit rows; one extra row means more pages.
func (rt *Router) listBreadcrumbs(ctx context.Context, actor domain.Actor, afterID int64, limit int) (breadcrumbsPageResponse, error) {
	page := breadcrumbsPageResponse{Items: []breadcrumbResponse{}}
	rows, err := rt.deps.UI.ListBreadcrumbs(ctx, uiports.UIBreadcrumbQuery{
		ForSession: actor.Kind == domain.ActorSession && actor.AgentID > 0,
		AgentID:    actor.AgentID,
		SessionID:  actor.SessionID,
		UserID:     actor.UserID,
		AfterID:    afterID,
		Limit:      limit,
	})
	if err != nil {
		return page, err
	}
	for _, row := range rows {
		if len(page.Items) >= limit {
			page.HasMore = true
			break
		}
		item := breadcrumbResponse{ID: row.ID, Kind: row.Kind, Line: row.Line, ThreadID: row.ThreadID}
		if row.FromName != nil && row.FromMachine != nil {
			handle := *row.FromName + "@" + *row.FromMachine
			item.From = &handle
		}
		item.CreatedAt = row.CreatedAt.UTC().Format(time.RFC3339Nano)
		page.Items = append(page.Items, item)
		id := item.ID
		page.NextCursor = &id
	}
	if !page.HasMore {
		page.NextCursor = nil
	}
	return page, nil
}
