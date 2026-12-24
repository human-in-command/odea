package session

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// usageMinutesMaxSpan bounds one minute-detail read, a span of a few hours.
const usageMinutesMaxSpan = 6 * time.Hour

// handleUsageSessionMinutes serves GET /api/v3/usage/sessions/{id}/minutes: the
// minute-by-minute detail and the handoff lineage of one session, over [from, to)
// (default: the last hour; at most six hours). It answers 404 for a session the
// caller may not see, so an agent never learns more than its owner's spaces allow.
func (h *Handler) handleUsageSessionMinutes(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUsageActor(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	sessionID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || sessionID <= 0 {
		httpx.WriteError(w, r, h.deps.Logger, invalidUsageField("id", r.PathValue("id"), "Use a positive session ID."))
		return
	}
	now := h.deps.Clock.Now().UTC()
	from, to, err := parseUsageMinutesRange(r, now)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	notFound := domain.NotFound(apiv3.CodeNotFound, "Session not found.", "Check the session ID.")
	if h.deps.Sessions == nil {
		httpx.WriteError(w, r, h.deps.Logger, notFound)
		return
	}
	// Access is decided before any read: an invisible, foreign or absent session
	// all answer the same 404.
	if !h.usageSessionVisible(r, actor, sessionID, contextMode) {
		httpx.WriteError(w, r, h.deps.Logger, notFound)
		return
	}
	detail, err := h.deps.Sessions.GetUsageSessionMinutes(r.Context(), actor.UserID, sessionID, from, to)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !detail.Found {
		httpx.WriteError(w, r, h.deps.Logger, notFound)
		return
	}
	detail.Events = h.maskHiddenEventTargets(r, actor, contextMode, detail.Events)
	minutes, totals := domain.BuildUsageSessionMinutes(detail.Session.StartedAt, from, to, detail.Minutes, detail.Events)
	httpx.WriteJSON(w, http.StatusOK, h.usageMinutesResponse(r, actor, contextMode, detail, from, to, minutes, totals))
}

func (h *Handler) usageMinutesResponse(
	r *http.Request,
	actor domain.Actor,
	contextMode string,
	detail sessionapp.UsageSessionMinutes,
	from, to time.Time,
	minutes []apiv3.UsageSessionMinuteItem,
	totals apiv3.UsageMeasureTotals,
) apiv3.UsageSessionMinutesResponse {
	// Unknown is null: an agent never gets the chain (it can run through other
	// spaces) and a failed read gives none. An empty list is a successful read
	// of a session without chain.
	var step []apiv3.UsageLineageStep
	unread := detail.Unread
	if actor.Kind != domain.ActorSession {
		data, err := h.deps.Sessions.GetUsageLineage(r.Context(), actor.UserID, []int64{detail.Session.ID})
		if err != nil {
			unread = h.noteUnread(r.Context(), unread, apiv3.UnreadPartSessionLineage, err)
		} else {
			visibleUnread := sessionapp.NewUnreadParts(h.deps.Logger)
			visible := h.lineageVisibility(r.Context(), actor.UserID, data, contextMode, visibleUnread)
			// the same failed read may already be named: each part is kept once
			visibleUnread.Add(unread...)
			unread = visibleUnread.List()
			step = domain.BuildUsageLineage(detail.Session.ID, data.Edges, data.Sessions, visible)
			if step == nil {
				step = []apiv3.UsageLineageStep{}
			}
		}
	}
	s := detail.Session
	resp := apiv3.UsageSessionMinutesResponse{
		SessionID: s.ID, Tool: s.Tool, Model: s.Model,
		ThreadID: detail.ThreadID, ThreadSubject: detail.ThreadSubject,
		From: from.Format(time.RFC3339Nano), To: to.Format(time.RFC3339Nano),
		Totals: totals, Lineage: step, Minutes: minutes, Unread: unread,
		Code: usageStrPtr(s.Code), Role: usageStrPtr(s.Role), AccountLabel: usageStrPtr(s.AccountLabel),
	}
	if s.BillingTier != "" {
		t := s.BillingTier
		resp.BillingTier = &t
	}
	return resp
}

// usageSessionVisible tells whether the caller may see one session: an operator
// under the requested context, an agent session also bounded to its own spaces.
func (h *Handler) usageSessionVisible(r *http.Request, actor domain.Actor, sessionID int64, contextMode string) bool {
	ids := []int64{sessionID}
	if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
		ids = append(ids, actor.SessionID)
	}
	spaces, _ := h.resolveUsageSessionSpaces(r.Context(), actor.UserID, ids)
	caller, known := spaces[actor.SessionID]
	return domain.UsageSessionVisibleToActor(actor, caller, known, spaces[sessionID], contextMode)
}

func parseUsageMinutesRange(r *http.Request, now time.Time) (time.Time, time.Time, error) {
	q := r.URL.Query()
	to := now.Truncate(time.Minute).Add(time.Minute)
	from := to.Add(-time.Hour)
	parse := func(field string) (*time.Time, error) {
		raw := strings.TrimSpace(q.Get(field))
		if raw == "" {
			return nil, nil
		}
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, invalidUsageField(field, raw, "Use an RFC 3339 timestamp.")
		}
		t = t.UTC()
		return &t, nil
	}
	pf, err := parse("from")
	if err != nil {
		return from, to, err
	}
	pt, err := parse("to")
	if err != nil {
		return from, to, err
	}
	switch {
	case pf != nil && pt != nil:
		from, to = *pf, *pt
	case pf != nil:
		from, to = *pf, pf.Add(time.Hour)
	case pt != nil:
		from, to = pt.Add(-time.Hour), *pt
	}
	if !from.Before(to) {
		return from, to, invalidUsageField("from", q.Get("from"), "'from' must be before 'to'.")
	}
	if to.Sub(from) > usageMinutesMaxSpan {
		return from, to, invalidUsageField("to", q.Get("to"), "Ask for at most six hours at a time.")
	}
	return from, to, nil
}

// maskHiddenEventTargets drops the target session of a handoff event when the
// caller may not see that session (other space, other context, spaces unknown).
// The event itself stays: it belongs to the requested session.
func (h *Handler) maskHiddenEventTargets(r *http.Request, actor domain.Actor, contextMode string, events []domain.UsageHandoffEventInput) []domain.UsageHandoffEventInput {
	ids := make([]int64, 0, len(events)+1)
	for _, e := range events {
		if e.TargetSessionID != nil {
			ids = append(ids, *e.TargetSessionID)
		}
	}
	if len(ids) == 0 {
		return events
	}
	if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
		ids = append(ids, actor.SessionID)
	}
	spaces, _ := h.resolveUsageSessionSpaces(r.Context(), actor.UserID, ids)
	caller, known := spaces[actor.SessionID]
	out := make([]domain.UsageHandoffEventInput, len(events))
	copy(out, events)
	for i := range out {
		t := out[i].TargetSessionID
		if t == nil {
			continue
		}
		if !domain.UsageSessionVisibleToActor(actor, caller, known, spaces[*t], contextMode) {
			out[i].TargetSessionID = nil
		}
	}
	return out
}
