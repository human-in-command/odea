package memory

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleSearch(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	in := domain.MemorySearchInput{
		Text:    r.URL.Query().Get("q"),
		Scope:   r.URL.Query().Get("in"),
		Project: r.URL.Query().Get("project"),
		Before:  r.URL.Query().Get("before"),
		Limit:   httpx.QueryInt(r, "limit", domain.MemorySearchLimitDefault),
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("thread")); raw != "" {
		id, err := httpx.ParsePositiveID(raw, "thread")
		if err != nil {
			httpx.WriteError(w, r, h.logger, err)
			return
		}
		in.ThreadID = id
	}
	out, err := h.search.Find(r.Context(), actor, in)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	if out.AccessFailed != nil && h.logger != nil {
		h.logger.Warn("search results left out: access check failed",
			slog.String("request_id", httpx.RequestIDFromContext(r.Context())),
			slog.String("cause", out.AccessFailed.Error()))
	}
	httpx.WriteJSON(w, http.StatusOK, searchResponse(out.Page, h.authorNames(r.Context(), actor, out.Page.Matches)))
}

// authorNames returns the name the actor may read for each author: the agents
// of someone else show by their public name.
func (h *Handler) authorNames(ctx context.Context, actor domain.Actor, matches []domain.MemoryMatch) map[int64]string {
	ids := make([]int64, 0, len(matches))
	for _, m := range matches {
		ids = append(ids, m.AuthorAgentID)
	}
	ids = httpx.DedupePositiveIDsHTTP(ids)
	names := make(map[int64]string, len(ids))
	if h.reads == nil || len(ids) == 0 {
		return names
	}
	rows, _ := h.reads.LookupAgentIdentities(ctx, actor.UserID, ids, nil) // best effort: the dropped value is the sessions map, not an error
	name := httpx.NamerFromRows(actor.UserID, rows)
	for id, row := range rows {
		names[id] = name(id, row.Handle)
	}
	return names
}

// searchResponse writes a page; an unnamed author is left out, never guessed.
func searchResponse(page domain.MemorySearchPage, authors map[int64]string) apiv3.MemorySearchResponse {
	out := apiv3.MemorySearchResponse{
		Results:  make([]apiv3.MemorySearchResult, 0, len(page.Matches)),
		Joinable: make([]apiv3.MemoryJoinableThread, 0, len(page.Joinable)),
	}
	for _, m := range page.Matches {
		out.Results = append(out.Results, apiv3.MemorySearchResult{
			Kind:          m.Kind,
			ID:            m.ID,
			ThreadID:      m.ThreadID,
			ThreadSubject: m.ThreadSubject,
			At:            m.At.UTC().Format(time.RFC3339Nano),
			Author:        authors[m.AuthorAgentID],
			Excerpt:       m.Excerpt(page.Terms),
			Open:          m.OpenCommand(),
			Question:      m.DecisionFields.Question,
			Answer:        m.DecisionFields.Answer,
			AnswerText:    m.DecisionFields.AnswerText,
			Automatic:     m.DecisionFields.Automatic,
		})
	}
	for _, j := range page.Joinable {
		out.Joinable = append(out.Joinable, apiv3.MemoryJoinableThread{
			ThreadID: j.ThreadID,
			Subject:  j.Subject,
			Matches:  j.Matches,
			Join:     j.JoinCommand(),
		})
	}
	if page.Next != nil {
		out.Next = page.Next.Encode()
	}
	return out
}
