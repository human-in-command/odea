package session

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func (h *Handler) handleCapabilities(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, h.deps.Sessions.Capabilities())
}

func (h *Handler) handleDeclareSession(w http.ResponseWriter, r *http.Request) {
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
		FolderProof    string `json:"folder_proof"`
		PathCaseInsens bool   `json:"path_case_insensitive"`
		Action         *int64 `json:"action"`
		ActionID       *int64 `json:"action_id"`
		LaunchActionID *int64 `json:"launch_action_id"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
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
	res, err := h.deps.Sessions.DeclareSession(r.Context(), actor, sessionapp.DeclareSessionInput{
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

		FolderProof:         body.FolderProof,
		PathCaseInsensitive: body.PathCaseInsens,
		ActionID:            launchActionID,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resp := apiv3.DeclareSessionResponse{
		SessionID:      res.Session.ID,
		Code:           res.Session.Code,
		Outcome:        apiv3.SessionStartOutcome(res.Outcome),
		Adapter:        res.Session.Adapter,
		WakeMode:       res.Session.WakeMode,
		Role:           res.Session.Role,
		RelaunchState:  apiv3.RelaunchState(res.Session.RelaunchState),
		RelaunchOf:     res.RelaunchOf,
		RelaunchOfCode: httpx.NullableStrPtr(res.RelaunchOfCode),
		RepositoryID:   res.RepositoryID,
		Identity: apiv3.DeclareSessionIdentity{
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

func (h *Handler) handleListSessions(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	list, err := h.deps.Sessions.ListSessions(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, listSessionsResponseJSON{Sessions: SessionsToJSON(list)})
}

type listUISessionsResponseJSON struct {
	Sessions []apiv3.Session `json:"sessions"`
	Items    []apiv3.Session `json:"items"`
}

func (h *Handler) handleGetSessionMe(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if actor.SessionID <= 0 {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeSessionRequired,
			"An active session header is required for /api/v3/sessions/me.",
			"Provide X-Odea-Session alongside X-Odea-Token.",
		))
		return
	}
	detail, err := h.deps.Sessions.GetSession(r.Context(), actor, actor.SessionID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, SessionToJSON(detail))
}

func (h *Handler) handleGetSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	detail, err := h.deps.Sessions.GetSession(r.Context(), actor, sessionID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, SessionToJSON(detail))
}

func (h *Handler) decodePatchSessionStringField(w http.ResponseWriter, r *http.Request, raw map[string]json.RawMessage, field, why, whatToDo string, dst *string) (present, ok bool) {
	rawVal, exists := raw[field]
	if !exists {
		return false, true
	}
	if string(rawVal) == "null" {
		return true, true
	}
	var s string
	if err := json.Unmarshal(rawVal, &s); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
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

func (h *Handler) handlePatchSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var raw map[string]json.RawMessage
	if err := httpx.DecodeJSON(w, r, &raw, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var in sessionapp.PatchSessionInput
	var present, ok bool
	present, ok = h.decodePatchSessionStringField(w, r, raw, "role", "Role must be a string or null.", "Provide a string role or null to clear it.", &in.Role)
	in.HasRole = present
	if !ok {
		return
	}
	present, ok = h.decodePatchSessionStringField(w, r, raw, "presence", "presence must be a string or null.", "Provide available, busy, away, or null.", &in.Presence)
	in.HasPresence = present
	if !ok {
		return
	}
	present, ok = h.decodePatchSessionStringField(w, r, raw, "presence_note", "presence_note must be a string or null.", "Provide a string presence note or null.", &in.PresenceNote)
	in.HasPresenceNote = present
	if !ok {
		return
	}
	updated, err := h.deps.Sessions.PatchSession(r.Context(), actor, sessionID, in)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resp := SessionToJSON(updated)
	if h.deps.HasOrchestration {
		presMap := httpx.GetSessionPresences(r.Context(), h.deps.Ephemeral, []int64{updated.ID})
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
	if h.deps.EventBus != nil && (in.HasPresence || in.HasPresenceNote || in.HasRole) {
		payload, _ := json.Marshal(patchSessionPresenceEventJSON{SessionID: updated.ID})
		ev := ports.Event{
			Type:       "session.presence",
			Payload:    payload,
			OccurredAt: h.deps.Clock.Now().UTC(),
		}
		if updated.OwnerUserID > 0 {
			ch := httpx.UIUserEventChannel(updated.OwnerUserID)
			ev.Channel = ch
			_ = h.deps.EventBus.Publish(r.Context(), ch, ev)
		}
		if h.deps.PublishSessionTeamUIEventAsync != nil {
			h.deps.PublishSessionTeamUIEventAsync(r.Context(), []int64{updated.ID}, "session.presence")
		}
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

type deleteSessionResponseJSON struct {
	SessionID int64                   `json:"session_id"`
	EndedAt   *string                 `json:"ended_at"`
	EndReason *apiv3.SessionEndReason `json:"end_reason"`
	Reason    *string                 `json:"reason"`
}

func (h *Handler) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	closed, err := h.deps.Sessions.CloseSession(r.Context(), actor, sessionID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, deleteSessionResponseJSON{
		SessionID: closed.ID,
		EndedAt:   httpx.NullableTimeStr(closed.EndedAt),
		EndReason: NullableSessionEndReason(closed.EndReason),
		Reason:    httpx.NullableStrPtr(strings.TrimSpace(body.Reason)),
	})
}

func (h *Handler) handleListConnectorSessions(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	list, err := h.deps.Sessions.ListConnectorSessions(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := SessionsToJSON(list)
	if len(list) > 0 {
		sids := make([]int64, 0, len(list))
		for _, s := range list {
			sids = append(sids, s.ID)
		}
		type connMeta struct {
			deliverer  *string
			measuredAt *time.Time
		}
		metaByID := make(map[int64]connMeta, len(sids))
		for _, m := range h.deps.Sessions.ListConnectorSessionMeta(r.Context(), sids) {
			metaByID[m.SessionID] = connMeta{deliverer: m.Deliverer, measuredAt: m.MeasuredAt}
		}
		for i, s := range list {
			if cm, ok := metaByID[s.ID]; ok {
				items[i].Deliverer = httpx.OptPtr(cm.deliverer)
				items[i].MeasuredAt = httpx.OptPtr(httpx.NullableTimeStr(cm.measuredAt))
			} else {
				items[i].Deliverer = httpx.OptNull[string]()
				items[i].MeasuredAt = httpx.OptNull[string]()
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorSessionsResponse{
		Machine:  actor.MachineName,
		Sessions: items,
	})
}
