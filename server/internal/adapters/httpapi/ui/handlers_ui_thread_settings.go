package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// ThreadPinJSON is the POST /api/v3/ui/threads/{thread_id}/pin response.
type ThreadPinJSON struct {
	ThreadID int64             `json:"thread_id"`
	Pinned   bool              `json:"pinned"`
	Already  bool              `json:"already"`
	Mark     ThreadPinMarkJSON `json:"mark"`
}

// ThreadPinSetJSON is the PUT /api/v3/ui/threads/{thread_id}/pin response.
type ThreadPinSetJSON struct {
	ThreadID int64             `json:"thread_id"`
	Pinned   bool              `json:"pinned"`
	Mark     ThreadPinMarkJSON `json:"mark"`
}

// ThreadPinMarkJSON describes the thread pin mark on pin responses.
type ThreadPinMarkJSON struct {
	Kind  domain.ThreadMarkKind `json:"kind"`
	Note  *string               `json:"note"`
	Since string                `json:"since"`
}

type threadUnpinnedJSON struct {
	ThreadID int64 `json:"thread_id"`
	Pinned   bool  `json:"pinned"`
}

type wakeupPreviewJSON struct {
	Summary string `json:"summary"`
	First   string `json:"first"`
	End     string `json:"end"`
	Count   int    `json:"count"`
}

type threadAccessJSON struct {
	ID      int64               `json:"id"`
	Access  domain.ThreadAccess `json:"access"`
	Changed bool                `json:"changed"`
}

type openThreadToTeamJSON struct {
	ID             int64  `json:"id"`
	TeamVisibility string `json:"team_visibility"`
	OK             bool   `json:"ok"`
}

type networkColorJSON struct {
	Repo  string  `json:"repo"`
	Slot  *int    `json:"slot"`
	Color *string `json:"color"`
}

type joinRequestDismissedJSON struct {
	OK        bool  `json:"ok"`
	RequestID int64 `json:"request_id"`
	Dismissed bool  `json:"dismissed"`
}

type joinRequestRejectedJSON struct {
	OK        bool  `json:"ok"`
	RequestID int64 `json:"request_id"`
	Rejected  bool  `json:"rejected"`
}

type breadcrumbCreatedEventJSON struct {
	BreadcrumbID int64 `json:"breadcrumb_id"`
	ThreadID     int64 `json:"thread_id"`
	SessionID    int64 `json:"session_id"`
}

func (h *Handler) handleUIPinThread(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadVisibleThread(r.Context(), actor.UserID, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	res, err := h.deps.UI.PinThread(r.Context(), actor, threadID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ThreadPinJSON{
		ThreadID: res.ThreadID,
		Pinned:   res.Pinned,
		Already:  res.Already,
		Mark: ThreadPinMarkJSON{
			Kind:  domain.ThreadMarkKind(res.Kind),
			Note:  nil,
			Since: res.Since.Format(time.RFC3339Nano),
		},
	})
}

func (h *Handler) handleUISetThreadPin(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadVisibleThread(r.Context(), actor.UserID, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Kind string  `json:"kind"`
		Note *string `json:"note"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	res, err := h.deps.UI.SetThreadPinMark(r.Context(), actor, threadID, body.Kind, body.Note)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ThreadPinSetJSON{
		ThreadID: res.ThreadID,
		Pinned:   res.Pinned,
		Mark: ThreadPinMarkJSON{
			Kind:  domain.ThreadMarkKind(res.Kind),
			Note:  res.Note,
			Since: res.Since.Format(time.RFC3339Nano),
		},
	})
}

func (h *Handler) handleUIUnpinThread(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadVisibleThread(r.Context(), actor.UserID, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	if err := h.deps.UI.UnpinThread(r.Context(), actor, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, threadUnpinnedJSON{
		ThreadID: threadID,
		Pinned:   false,
	})
}

func (h *Handler) handleUIWakeupPreview(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadVisibleThread(r.Context(), actor.UserID, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		In              string  `json:"in"`
		To              string  `json:"to"`
		At              string  `json:"at"`
		FirstFireAt     string  `json:"first_fire_at"`
		Every           string  `json:"every"`
		EveryInterval   string  `json:"every_interval"`
		IntervalSeconds *int    `json:"interval_seconds"`
		Until           string  `json:"until"`
		EndsAt          string  `json:"ends_at"`
		Times           *int    `json:"times"`
		Days            *string `json:"days"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()

	atVal := strings.TrimSpace(body.At)
	if atVal == "" {
		atVal = strings.TrimSpace(body.FirstFireAt)
	}
	untilVal := strings.TrimSpace(body.Until)
	if untilVal == "" {
		untilVal = strings.TrimSpace(body.EndsAt)
	}
	everyVal := strings.TrimSpace(body.Every)
	everyIntervalVal := strings.TrimSpace(body.EveryInterval)
	if everyVal == "" && body.Days != nil {
		everyVal = strings.TrimSpace(*body.Days)
	}
	if everyIntervalVal == "" && body.IntervalSeconds != nil && *body.IntervalSeconds >= 60 {
		everyIntervalVal = fmt.Sprintf("%ds", *body.IntervalSeconds)
	}
	// If legacy callers send a duration in `every` (e.g. "30m"), treat it as `every_interval`.
	if everyIntervalVal == "" && everyVal != "" {
		if dur, err := time.ParseDuration(everyVal); err == nil && dur >= time.Minute {
			everyIntervalVal = everyVal
			everyVal = ""
		}
	}

	inVal := strings.TrimSpace(body.In)
	toVal := strings.TrimSpace(body.To)
	if inVal == "" && toVal == "" && atVal == "" {
		inVal = "30m"
	}

	sched, ref := domain.ParseWakeupScheduleSpec(domain.WakeupScheduleSpec{
		In:            inVal,
		To:            toVal,
		At:            atVal,
		Every:         everyVal,
		EveryInterval: everyIntervalVal,
		Until:         untilVal,
		Times:         body.Times,
		Location:      h.deps.Location,
	}, now)
	if ref != nil {
		httpx.WriteError(w, r, h.deps.Logger, ref)
		return
	}
	summary := fmt.Sprintf("Scheduled at %s (%d time(s))", sched.FirstFireAt.Format("2006-01-02 15:04 UTC"), sched.Count)
	httpx.WriteJSON(w, http.StatusOK, wakeupPreviewJSON{
		Summary: summary,
		First:   sched.FirstFireAt.Format(time.RFC3339Nano),
		End:     sched.EndsAt.Format(time.RFC3339Nano),
		Count:   sched.Count,
	})
}

func (h *Handler) handleAdminSetThreadGoal(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.SetThreadGoal == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("messaging service not configured"))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Goal string `json:"goal"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.SetThreadGoal(r.Context(), actor, threadID, body.Goal, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) handleAdminConfirmThreadGoal(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.ConfirmThreadGoal == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("messaging service not configured"))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.ConfirmThreadGoal(r.Context(), actor, threadID, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) handleUISetThreadAccess(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Access string `json:"access"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	t, err := h.LoadVisibleThread(r.Context(), actor.UserID, threadID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	res, err := h.deps.UI.SetThreadAccess(r.Context(), actor, threadID, t.State, t.Scope, t.Access, body.Access)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, threadAccessJSON{
		ID:      res.ID,
		Access:  domain.ThreadAccess(res.Access),
		Changed: res.Changed,
	})
}

func (h *Handler) handleUIOpenThreadToTeam(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.openThreadToTeam(w, r, actor)
}

func (h *Handler) handleAgentOpenThreadToTeam(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || (actor.Kind != domain.ActorSession && actor.Kind != domain.ActorOperator) {
		httpx.WriteError(w, r, h.deps.Logger, domain.Unauthorized(
			apiv3.CodeSessionRequired,
			"An authenticated agent session or UI operator is required.",
			"Provide X-Odea-Session alongside X-Odea-Token.",
		))
		return
	}
	h.openThreadToTeam(w, r, actor)
}

func (h *Handler) openThreadToTeam(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	t, err := h.LoadVisibleThread(r.Context(), actor.UserID, threadID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	if err := h.deps.UI.OpenThreadToTeam(r.Context(), actor, threadID, t.Scope, body.Confirm); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, openThreadToTeamJSON{
		ID:             threadID,
		TeamVisibility: "team",
		OK:             true,
	})
}

func (h *Handler) handleUISetNetworkColor(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Repo  string  `json:"repo"`
		Slot  *int    `json:"slot"`
		Color *string `json:"color"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	res, err := h.deps.UI.SetNetworkColor(r.Context(), actor, body.Repo, body.Slot, body.Color)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, networkColorJSON{
		Repo:  res.Repo,
		Slot:  res.Slot,
		Color: res.Color,
	})
}

func (h *Handler) handleUIDismissJoinRequest(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	reqID, err := httpx.ParsePositiveID(r.PathValue("request_id"), "request_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	if err := h.deps.UI.DismissJoinRequest(r.Context(), actor, reqID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, joinRequestDismissedJSON{OK: true, RequestID: reqID, Dismissed: true})
}

func (h *Handler) handleUIRejectJoinRequest(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	reqID, err := httpx.ParsePositiveID(r.PathValue("request_id"), "request_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		_ = httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes)
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	res, err := h.deps.UI.RejectJoinRequest(r.Context(), actor, reqID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.EventBus != nil && res.MachineID > 0 {
		raw, mErr := json.Marshal(breadcrumbCreatedEventJSON{
			BreadcrumbID: res.BreadcrumbID,
			ThreadID:     res.ThreadID,
			SessionID:    res.SessionID,
		})
		if mErr == nil {
			_ = h.deps.EventBus.Publish(r.Context(), fmt.Sprintf("machine_%d", res.MachineID), ports.Event{
				Channel:    fmt.Sprintf("machine_%d", res.MachineID),
				Type:       "breadcrumb.created",
				Payload:    raw,
				OccurredAt: h.deps.Clock.Now().UTC(),
			})
		}
	}
	httpx.WriteJSON(w, http.StatusOK, joinRequestRejectedJSON{OK: true, RequestID: reqID, Rejected: true})
}
