package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// usageMinutesMaxSpan bounds one minute-detail read, a span of a few hours.
const usageMinutesMaxSpan = 6 * time.Hour

// handleUsageSessionMinutes serves GET /api/v3/usage/sessions/{id}/minutes: the
// minute-by-minute detail and the handoff lineage of one session, over [from, to)
// (default: the last hour; at most six hours). It answers 404 for a session the
// caller may not see, so an agent never learns more than its owner's spaces allow.
func (rt *Router) handleUsageSessionMinutes(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUsageActor(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	sessionID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || sessionID <= 0 {
		WriteError(w, r, rt.deps.Logger, invalidUsageField("id", r.PathValue("id"), "Use a positive session ID."))
		return
	}
	now := rt.deps.Clock.Now().UTC()
	from, to, err := parseUsageMinutesRange(r, now)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	contextMode, err := rt.contextModeParam(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	notFound := domain.NotFound(apiv3.CodeNotFound, "Session not found.", "Check the session ID.")
	if rt.deps.Sessions == nil {
		WriteError(w, r, rt.deps.Logger, notFound)
		return
	}
	detail, err := rt.deps.Sessions.GetUsageSessionMinutes(r.Context(), actor.UserID, sessionID, from, to)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !detail.Found || !rt.usageSessionVisible(r, actor, sessionID, contextMode) {
		WriteError(w, r, rt.deps.Logger, notFound)
		return
	}
	minutes, totals := domain.BuildUsageSessionMinutes(detail.Session.StartedAt, from, to, detail.Minutes, detail.Events)
	WriteJSON(w, http.StatusOK, rt.usageMinutesResponse(r, actor, detail, from, to, minutes, totals))
}

func (rt *Router) usageMinutesResponse(
	r *http.Request,
	actor domain.Actor,
	detail app.UsageSessionMinutes,
	from, to time.Time,
	minutes []apiv3.UsageSessionMinuteItem,
	totals apiv3.UsageMeasureTotals,
) apiv3.UsageSessionMinutesResponse {
	step := domain.BuildUsageLineage(detail.Session.ID, nil, nil)
	// A chain can run through sessions of other spaces: an agent never gets it.
	if actor.Kind != domain.ActorSession {
		if data, err := rt.deps.Sessions.GetUsageLineage(r.Context(), actor.UserID, []int64{detail.Session.ID}); err == nil {
			step = domain.BuildUsageLineage(detail.Session.ID, data.Edges, data.Sessions)
		}
	}
	if step == nil {
		step = []apiv3.UsageLineageStep{}
	}
	s := detail.Session
	resp := apiv3.UsageSessionMinutesResponse{
		SessionID: s.ID, Tool: s.Tool, Model: s.Model,
		ThreadID: detail.ThreadID, ThreadSubject: detail.ThreadSubject,
		From: from.Format(time.RFC3339Nano), To: to.Format(time.RFC3339Nano),
		Totals: totals, Lineage: step, Minutes: minutes,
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
func (rt *Router) usageSessionVisible(r *http.Request, actor domain.Actor, sessionID int64, contextMode string) bool {
	ids := []int64{sessionID}
	if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
		ids = append(ids, actor.SessionID)
	}
	spaces := rt.resolveUsageSessionSpaces(r.Context(), actor.UserID, ids)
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
