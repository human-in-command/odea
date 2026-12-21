package auth

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

type authRefusalEntryJSON struct {
	Reason   string `json:"reason"`
	Subject  string `json:"subject"`
	SourceIP string `json:"source_ip"`
	FirstAt  string `json:"first_at"`
	LastAt   string `json:"last_at"`
	Count    int    `json:"count"`
}

type adminRefusalsResponseJSON struct {
	Items      []authRefusalEntryJSON `json:"items"`
	Total      int64                  `json:"total"`
	HasMore    bool                   `json:"has_more"`
	NextCursor *string                `json:"next_cursor"`
}

func (h *handler) handleAdminRefusals(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.ActorFromContext(r.Context())
	if !ok || !actor.CanAdmin() {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Platform administrator privileges are required to inspect refusals.",
			"Authenticate as a platform administrator and retry.",
		))
		return
	}
	limit := httpx.QueryInt(r, "limit", 50)
	if limit < 1 {
		limit = 1
	}
	if limit > 200 {
		limit = 200
	}
	offset := 0
	if rawAfter := strings.TrimSpace(r.URL.Query().Get("after")); rawAfter != "" {
		if parsed, err := strconv.Atoi(rawAfter); err == nil && parsed > 0 {
			offset = parsed
		}
	}

	items := make([]authRefusalEntryJSON, 0)
	var total int64
	if h.deps.Auth != nil {
		rows, count, err := h.deps.Auth.ListAuthRefusals(r.Context(), limit, offset)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		total = count
		for _, row := range rows {
			items = append(items, authRefusalEntryJSON{
				Reason:   row.Reason,
				Subject:  row.Subject,
				SourceIP: row.SourceIP,
				FirstAt:  row.FirstAt.UTC().Format(time.RFC3339Nano),
				LastAt:   row.LastAt.UTC().Format(time.RFC3339Nano),
				Count:    row.Count,
			})
		}
	}

	hasMore := int64(offset+len(items)) < total
	var nextCursor *string
	if hasMore {
		nextCursor = httpx.PtrOf(strconv.Itoa(offset + len(items)))
	}
	httpx.WriteJSON(w, http.StatusOK, adminRefusalsResponseJSON{
		Items:      items,
		Total:      total,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}

type writeRefusalEntryJSON struct {
	ID        int64   `json:"id"`
	At        string  `json:"at"`
	SessionID *int64  `json:"session_id"`
	AgentID   *int64  `json:"agent_id"`
	ThreadID  *int64  `json:"thread_id"`
	Operation string  `json:"operation"`
	Status    int     `json:"status"`
	Code      string  `json:"code"`
	UserAgent *string `json:"user_agent"`
}

type adminWriteRefusalsResponseJSON struct {
	Items      []writeRefusalEntryJSON `json:"items"`
	Total      int64                   `json:"total"`
	HasMore    bool                    `json:"has_more"`
	NextCursor *string                 `json:"next_cursor"`
}

func (h *handler) handleAdminWriteRefusals(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.ActorFromContext(r.Context())
	if !ok || !actor.CanAdmin() {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Platform administrator privileges are required to inspect write refusals.",
			"Authenticate as a platform administrator and retry.",
		))
		return
	}
	limit := httpx.QueryInt(r, "limit", 50)
	if limit < 1 {
		limit = 1
	}
	if limit > 200 {
		limit = 200
	}
	offset := 0
	if rawAfter := strings.TrimSpace(r.URL.Query().Get("after")); rawAfter != "" {
		if parsed, err := strconv.Atoi(rawAfter); err == nil && parsed > 0 {
			offset = parsed
		}
	}
	codeFilter, sinceTime, ok := h.parseAdminWriteRefusalFilters(w, r)
	if !ok {
		return
	}

	items := make([]writeRefusalEntryJSON, 0)
	var total int64
	if h.deps.Auth != nil {
		rows, count, err := h.deps.Auth.ListWriteRefusals(r.Context(), authports.WriteRefusalFilter{Code: codeFilter, Since: sinceTime}, limit, offset)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		total = count
		for _, row := range rows {
			items = append(items, writeRefusalEntryJSON{
				ID:        row.ID,
				At:        row.At.UTC().Format(time.RFC3339Nano),
				SessionID: row.SessionID,
				AgentID:   row.AgentID,
				ThreadID:  row.ThreadID,
				Operation: row.Operation,
				Status:    row.Status,
				Code:      row.Code,
				UserAgent: row.UserAgent,
			})
		}
	}

	hasMore := int64(offset+len(items)) < total
	var nextCursor *string
	if hasMore {
		nextCursor = httpx.PtrOf(strconv.Itoa(offset + len(items)))
	}
	httpx.WriteJSON(w, http.StatusOK, adminWriteRefusalsResponseJSON{
		Items:      items,
		Total:      total,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}

func (h *handler) parseAdminWriteRefusalFilters(w http.ResponseWriter, r *http.Request) (string, *time.Time, bool) {
	codeFilter := strings.TrimSpace(r.URL.Query().Get("code"))
	if len(codeFilter) > 60 {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"code filter must be at most 60 characters.",
			"Provide a valid refusal code.",
		))
		return "", nil, false
	}
	var sinceTime *time.Time
	if rawSince := strings.TrimSpace(r.URL.Query().Get("since")); rawSince != "" {
		parsed, err := time.Parse(time.RFC3339Nano, rawSince)
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, rawSince)
		}
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("since: unreadable timestamp (%q).", rawSince),
				"Provide an ISO 8601 timestamp, e.g. 2026-10-01T00:00:00Z.",
			))
			return "", nil, false
		}
		utc := parsed.UTC()
		sinceTime = &utc
	}
	return codeFilter, sinceTime, true
}
