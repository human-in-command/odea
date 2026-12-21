package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type adminMachineTokenJSON struct {
	IssuedAt   string  `json:"issued_at"`
	IssuedVia  string  `json:"issued_via"`
	LastUsedAt *string `json:"last_used_at"`
	UsesCount  int64   `json:"uses_count"`
	LastIP     *string `json:"last_ip"`
}

type adminMachineIdentityJSON struct {
	Name              string  `json:"name"`
	AgentType         string  `json:"agent_type"`
	Repo              string  `json:"repo"`
	SessionsOpen      int     `json:"sessions_open"`
	SessionsListening int     `json:"sessions_listening"`
	LastSeenAt        *string `json:"last_seen_at"`
}

type listAdminMachinesResponseJSON struct {
	Items      []machineRecordJSON `json:"items"`
	Machines   []machineRecordJSON `json:"machines"`
	Total      int                 `json:"total"`
	HasMore    bool                `json:"has_more"`
	NextCursor *string             `json:"next_cursor"`
}

type listMachinesResponseJSON struct {
	Machines []machineRecordJSON `json:"machines"`
}

type listUIMachinesResponseJSON struct {
	Machines []machineRecordJSON `json:"machines"`
	Items    []machineRecordJSON `json:"items"`
}

func (rt *Router) handleListUIMachines(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	includeRetired := r.URL.Query().Get("retired") == "true" || r.URL.Query().Get("retired") == "1"
	list, err := rt.deps.Machines.ListMachines(r.Context(), actor, includeRetired)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	items := make([]machineRecordJSON, 0, len(list))
	for _, m := range list {
		items = append(items, machineToJSON(m))
	}
	httpx.WriteJSON(w, http.StatusOK, listUIMachinesResponseJSON{Machines: items, Items: items})
}

func (rt *Router) handleCapabilities(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, rt.deps.Sessions.Capabilities())
}

type declareSessionIdentityJSON struct {
	Handle    string `json:"handle"`
	Name      string `json:"name"`
	Machine   string `json:"machine"`
	AgentType string `json:"agent_type"`
	Repo      string `json:"repo"`
}

type declareSessionResponseJSON struct {
	SessionID      int64                         `json:"session_id"`
	Code           string                        `json:"code"`
	Outcome        domain.SessionStartOutcome    `json:"outcome"`
	Adapter        string                        `json:"adapter"`
	WakeMode       domain.WakeMode               `json:"wake_mode"`
	Role           string                        `json:"role"`
	RelaunchState  domain.RelaunchState          `json:"relaunch_state"`
	RelaunchOf     *int64                        `json:"relaunch_of"`
	RelaunchOfCode *string                       `json:"relaunch_of_code"`
	RepositoryID   *int64                        `json:"repository_id"`
	Identity       declareSessionIdentityJSON    `json:"identity"`
	Ignored        *[]domain.SessionIgnoredField `json:"ignored,omitempty"`
}

func (rt *Router) handleDeclareSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body struct {
		AgentType      string `json:"agent_type"`
		Adapter        string `json:"adapter"`
		Name           string `json:"name"`
		Repo           string `json:"repo"`
		Role           string `json:"role"`
		SessionKey     string `json:"session_key"`
		WakeMode       string `json:"wake_mode"`
		PID            *int   `json:"pid"`
		CWD            string `json:"cwd"`
		Remote         string `json:"remote"`
		RepoRoot       string `json:"repo_root"`
		Action         *int64 `json:"action"`
		ActionID       *int64 `json:"action_id"`
		LaunchActionID *int64 `json:"launch_action_id"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var launchActionID *int64
	for _, cand := range []*int64{body.Action, body.ActionID, body.LaunchActionID} {
		if cand != nil && *cand > 0 {
			id := *cand
			launchActionID = &id
			break
		}
	}
	res, err := rt.deps.Sessions.DeclareSession(r.Context(), actor, app.DeclareSessionInput{
		AgentType:  body.AgentType,
		Adapter:    body.Adapter,
		Name:       body.Name,
		Repo:       body.Repo,
		Role:       body.Role,
		SessionKey: body.SessionKey,
		WakeMode:   body.WakeMode,
		PID:        body.PID,
		CWD:        body.CWD,
		Remote:     body.Remote,
		RepoRoot:   body.RepoRoot,
		ActionID:   launchActionID,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	resp := declareSessionResponseJSON{
		SessionID:      res.Session.ID,
		Code:           res.Session.Code,
		Outcome:        domain.SessionStartOutcome(res.Outcome),
		Adapter:        res.Session.Adapter,
		WakeMode:       res.Session.WakeMode,
		Role:           res.Session.Role,
		RelaunchState:  domain.RelaunchState(res.Session.RelaunchState),
		RelaunchOf:     res.RelaunchOf,
		RelaunchOfCode: httpx.NullableStrPtr(res.RelaunchOfCode),
		RepositoryID:   res.RepositoryID,
		Identity: declareSessionIdentityJSON{
			Handle:    res.Session.Handle(),
			Name:      res.Session.AgentName,
			Machine:   res.Session.MachineName,
			AgentType: res.Session.AgentType,
			Repo:      res.Session.Repo,
		},
	}
	if len(res.Ignored) > 0 {
		ignored := res.Ignored
		resp.Ignored = &ignored
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

type listSessionsResponseJSON struct {
	Sessions []apiv3.Session `json:"sessions"`
}

func (rt *Router) handleListSessions(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	list, err := rt.deps.Sessions.ListSessions(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, listSessionsResponseJSON{Sessions: sessionsToJSON(list)})
}

type listUISessionsResponseJSON struct {
	Sessions []apiv3.Session `json:"sessions"`
	Items    []apiv3.Session `json:"items"`
}

func (rt *Router) handleGetSessionMe(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if actor.SessionID <= 0 {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeSessionRequired,
			"An active session header is required for /api/v3/sessions/me.",
			"Provide X-Odea-Session alongside X-Odea-Token.",
		))
		return
	}
	detail, err := rt.deps.Sessions.GetSession(r.Context(), actor, actor.SessionID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sessionToJSON(detail))
}

func (rt *Router) handleGetSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	detail, err := rt.deps.Sessions.GetSession(r.Context(), actor, sessionID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sessionToJSON(detail))
}

func (rt *Router) decodePatchSessionStringField(w http.ResponseWriter, r *http.Request, raw map[string]json.RawMessage, field, why, whatToDo string, dst *string) (present, ok bool) {
	rawVal, exists := raw[field]
	if !exists {
		return false, true
	}
	if string(rawVal) == "null" {
		return true, true
	}
	var s string
	if err := json.Unmarshal(rawVal, &s); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			why,
			whatToDo,
			apiv3.FieldProblem{Name: field, Problem: "must be string or null"},
		))
		return true, false
	}
	*dst = s
	return true, true
}

type patchSessionPresenceEventJSON struct {
	SessionID int64 `json:"session_id"`
}

func (rt *Router) handlePatchSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var raw map[string]json.RawMessage
	if err := httpx.DecodeJSON(w, r, &raw, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var in app.PatchSessionInput
	var present, ok bool
	present, ok = rt.decodePatchSessionStringField(w, r, raw, "role", "Role must be a string or null.", "Provide a string role or null to clear it.", &in.Role)
	in.HasRole = present
	if !ok {
		return
	}
	present, ok = rt.decodePatchSessionStringField(w, r, raw, "presence", "presence must be a string or null.", "Provide available, busy, away, or null.", &in.Presence)
	in.HasPresence = present
	if !ok {
		return
	}
	present, ok = rt.decodePatchSessionStringField(w, r, raw, "presence_note", "presence_note must be a string or null.", "Provide a string presence note or null.", &in.PresenceNote)
	in.HasPresenceNote = present
	if !ok {
		return
	}
	updated, err := rt.deps.Sessions.PatchSession(r.Context(), actor, sessionID, in)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	resp := sessionToJSON(updated)
	if rt.deps.Orchestration != nil {
		presMap := httpx.GetSessionPresences(r.Context(), rt.deps.Ephemeral, []int64{updated.ID})
		if p, ok := presMap[updated.ID]; ok {
			if p.Presence != "" {
				resp.Presence = httpx.OptValue(domain.PresenceState(p.Presence))
			} else {
				resp.Presence = httpx.OptNull[domain.PresenceState]()
			}
			resp.PresenceNote = httpx.OptPtr(httpx.NullableStrPtr(p.PresenceNote))
			resp.PresenceAt = httpx.OptPtr(httpx.NullableTimeStr(p.PresenceAt))
		}
	}
	if rt.deps.EventBus != nil && (in.HasPresence || in.HasPresenceNote || in.HasRole) {
		payload, _ := json.Marshal(patchSessionPresenceEventJSON{SessionID: updated.ID})
		ev := ports.Event{
			Type:       "session.presence",
			Payload:    payload,
			OccurredAt: rt.deps.Clock.Now().UTC(),
		}
		if updated.OwnerUserID > 0 {
			ch := httpx.UIUserEventChannel(updated.OwnerUserID)
			ev.Channel = ch
			_ = rt.deps.EventBus.Publish(r.Context(), ch, ev)
		}
		rt.publishSessionTeamUIEventAsync(r.Context(), []int64{updated.ID}, "session.presence")
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

type deleteSessionResponseJSON struct {
	SessionID int64                   `json:"session_id"`
	EndedAt   *string                 `json:"ended_at"`
	EndReason *apiv3.SessionEndReason `json:"end_reason"`
	Reason    *string                 `json:"reason"`
}

func nullableSessionEndReason(r apiv3.SessionEndReason) *apiv3.SessionEndReason {
	if r == "" {
		return nil
	}
	return &r
}

func (rt *Router) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
	}
	closed, err := rt.deps.Sessions.CloseSession(r.Context(), actor, sessionID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, deleteSessionResponseJSON{
		SessionID: closed.ID,
		EndedAt:   httpx.NullableTimeStr(closed.EndedAt),
		EndReason: nullableSessionEndReason(closed.EndReason),
		Reason:    httpx.NullableStrPtr(strings.TrimSpace(body.Reason)),
	})
}

func (rt *Router) parseAdminWriteRefusalFilters(w http.ResponseWriter, r *http.Request) (string, *time.Time, bool) {
	codeFilter := strings.TrimSpace(r.URL.Query().Get("code"))
	if len(codeFilter) > 60 {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(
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
			httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(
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

func assembleAdminMachines(list []domain.Machine, activeTokens map[int64]*adminMachineTokenJSON, mergedInto map[int64]string, identitiesByMachine map[int64][]adminMachineIdentityJSON, kind string, viewerUserID int64) []machineRecordJSON {
	items := make([]machineRecordJSON, 0, len(list))
	for _, m := range list {
		var tok *adminMachineTokenJSON
		if t, ok := activeTokens[m.ID]; ok {
			tok = t
		}
		if m.IsOperator {
			continue // not a machine
		}
		if kind != "" && m.Kind != kind {
			continue
		}
		obj := machineToJSON(m)
		obj.ActiveToken = tok
		// `mine`: the caller owns the machine.
		mine := m.OwnerUserID == viewerUserID
		obj.Mine = &mine
		if idents := identitiesByMachine[m.ID]; idents != nil {
			obj.Identities = idents
		}
		if target, ok := mergedInto[m.ID]; ok && target != "" {
			obj.MergedInto = &target
		}
		items = append(items, obj)
	}
	return items
}

// uiEventChannels lists the event channels the actor's stream subscribes to:
// their own and their teams', or their machine's.
func (rt *Router) uiEventChannels(ctx context.Context, actor domain.Actor) []string {
	channels := make([]string, 0, 4)
	if actor.UserID <= 0 {
		if actor.MachineID > 0 {
			channels = append(channels, fmt.Sprintf("machine_%d", actor.MachineID))
		}
		return channels
	}
	channels = append(channels, httpx.UIUserEventChannel(actor.UserID))
	if rt.deps.UI == nil {
		return channels
	}
	teamIDs, err := rt.deps.UI.ListUserTeamIDs(ctx, actor.UserID)
	if err != nil {
		return channels
	}
	for _, tid := range teamIDs {
		if tid > 0 {
			channels = append(channels, httpx.UITeamEventChannel(tid))
		}
	}
	return channels
}

func (rt *Router) handleUIEvents(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required for /api/v3/ui/events.",
			"Sign in via POST /api/v3/ui/login.",
		))
		return
	}
	if actor.Kind != domain.ActorOperator {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Human interface authentication is required for /api/v3/ui/events.",
			"Authenticate with an interface session cookie.",
		))
		return
	}
	if rt.deps.EventBus == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeHTTPError,
			"Real-time event bus is not configured on this server.",
			"Fall back to periodic polling or enable the event bus.",
		))
		return
	}

	channels := rt.uiEventChannels(r.Context(), actor)
	if len(channels) == 0 {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"An authenticated user identity is required for /api/v3/ui/events.",
			"Sign in via POST /api/v3/ui/login and retry.",
		))
		return
	}

	sub, err := rt.deps.EventBus.Subscribe(r.Context(), channels...)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("subscribe ui sse channels: %w", err))
		return
	}
	defer func() {
		// Best-effort unsubscribe on stream exit; context is already done or
		// the connection is closing.
		_ = sub.Close()
	}()

	if actor.Kind == domain.ActorOperator && actor.UserID > 0 {
		rt.presence.StreamOpened(actor.UserID, rt.deps.Clock.Now().UTC())
		defer func(uid int64) { rt.presence.StreamClosed(uid, rt.deps.Clock.Now().UTC()) }(actor.UserID)
	}
	rt.deps.Metrics.IncSSEStreams()
	defer rt.deps.Metrics.DecSSEStreams()

	// Exempt this long-lived SSE stream from the HTTP server's WriteTimeout.
	_ = httpx.DisableWriteDeadline(w)

	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	connectedPayload, err := json.Marshal(httpx.SseConnectedPayload{
		UserID:     actor.UserID,
		Channels:   channels,
		ServerTime: rt.deps.Clock.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return
	}
	if !httpx.WriteSSEFrame(w, rc, "connected", connectedPayload) {
		return
	}

	heartbeatInterval := rt.deps.SSEHeartbeatInterval
	if heartbeatInterval <= 0 {
		heartbeatInterval = httpx.DefaultSSEHeartbeatInterval
	}
	httpx.RelaySSE(r.Context(), w, rc, sub.Events(), heartbeatInterval)
}
