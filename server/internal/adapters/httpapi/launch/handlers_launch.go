package launch

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleRepositoryEndCheck(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body repositoryEndCheckBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Launches.RepositoryEndCheck(r.Context(), actor, sessionID, launchapp.RepositoryEndCheckInput{
		MergedOnMain:  body.MergedOnMain,
		MainBranch:    body.MainBranch,
		CommitsCount:  body.CommitsCount,
		CommandAccess: body.CommandAccess,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !res.Ask {
		httpx.WriteJSON(w, http.StatusOK, apiv3.RepositoryEndCheckResponse{
			Ask:      false,
			Reason:   res.Reason,
			Question: nil,
		})
		return
	}
	question := res.Question
	currentVersion := res.CurrentVersion
	httpx.WriteJSON(w, http.StatusOK, apiv3.RepositoryEndCheckResponse{
		Ask:            true,
		Question:       &question,
		RepositoryID:   res.RepositoryID,
		DisplayName:    res.DisplayName,
		CurrentVersion: &currentVersion,
		Describe:       res.Describe,
		Edit:           res.Edit,
		Verify:         res.Verify,
	})
}

type setSessionEffortResponseJSON = apiv3.SetSessionEffortResponse

func (h *Handler) handleSetSessionEffort(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body effortBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	act, err := h.deps.Launches.SetSessionEffort(r.Context(), actor, sessionID, body.Reasoning)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, setSessionEffortResponseJSON{
		ID:        act.ID,
		ActionID:  act.ID,
		State:     domain.ActionState(act.State),
		SessionID: sessionID,
		Reasoning: body.Reasoning,
	})
}

type terminateLaunchActionResponseJSON = apiv3.TerminateLaunchActionResponse

func (h *Handler) handleTerminateLaunchAction(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	actionID, err := httpx.ParsePositiveID(r.PathValue("action_id"), "action_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body launchReasonBody
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	act, sid, err := h.deps.Launches.TerminateLaunchAction(r.Context(), actor, actionID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resp := terminateLaunchActionResponseJSON{
		Action:   httpx.ActionToJSON(act),
		ActionID: act.ID,
		Launch:   actionID,
	}
	if sid != nil {
		resp.SessionID = sid
	}
	httpx.WriteJSON(w, http.StatusAccepted, resp)
}

func (h *Handler) handleLaunchThreadSession(w http.ResponseWriter, r *http.Request) {
	// The path is checked before the body is read, as the public route always did.
	if _, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id"); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body threadLaunchBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.launchThreadSession(w, r, launchapp.LaunchSessionInput{
		OriginThreadID:   body.OriginThreadID,
		Machine:          body.Machine,
		Tool:             body.Tool,
		Model:            body.Model,
		Level:            body.Level,
		ToolAccountID:    body.ToolAccountID,
		Role:             body.Role,
		Brief:            httpx.FirstNonEmpty(body.Brief, body.Instruction, body.Message),
		Repo:             httpx.FirstNonEmpty(body.Repository, body.Project, body.Repo),
		CWD:              httpx.FirstNonEmpty(body.Folder, body.CWD),
		Reasoning:        httpx.FirstNonEmpty(body.Reasoning, body.Effort),
		Isolation:        body.Isolation,
		PromptCacheTTL:   body.PromptCacheTTL,
		Confirm:          body.Confirm,
		ConfirmExhausted: body.ConfirmExhausted,
		ConfirmRunning:   body.ConfirmRunning,
		DocIDs:           body.DocIDs,
		DocReadOnly:      body.DocReadOnly || body.ReadOnly,
		ApprovedBy:       body.ApprovedBy,
		Because:          body.Because,
		OutputSchema:     body.OutputSchema,
	})
}

func (h *Handler) handleUILaunchThreadSession(writer http.ResponseWriter, request *http.Request) {
	var body uiThreadLaunchBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	h.launchThreadSession(writer, request, launchapp.LaunchSessionInput{
		OriginThreadID:   body.OriginThreadID,
		Machine:          body.Machine,
		Tool:             body.Tool,
		Model:            body.Model,
		Level:            body.Level,
		ToolAccountID:    body.ToolAccountID,
		Role:             body.Role,
		Brief:            body.Brief,
		Repo:             body.Repository,
		CWD:              body.Folder,
		Reasoning:        body.Reasoning,
		Isolation:        body.Isolation,
		PromptCacheTTL:   body.PromptCacheTTL,
		Confirm:          body.Confirm,
		ConfirmExhausted: body.ConfirmExhausted,
		ConfirmRunning:   body.ConfirmRunning,
		DocIDs:           body.DocIDs,
		DocReadOnly:      body.DocReadOnly,
		ApprovedBy:       body.ApprovedBy,
		Because:          body.Because,
		OutputSchema:     body.OutputSchema,
	})
}

func (h *Handler) launchThreadSession(writer http.ResponseWriter, request *http.Request, input launchapp.LaunchSessionInput) {
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if err := h.deps.VerifyThreadLaunchAccess(request.Context(), actor, threadID); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if domain.HasJSONValue(input.OutputSchema) && strings.HasPrefix(request.URL.Path, "/api/v3/ui/") {
		httpx.WriteError(writer, request, h.deps.Logger, domain.Forbidden(
			domain.CodeTaskContractAgentOnly,
			"Ephemeral task contracts (output_schema) are reserved for agent sessions and are not available on UI endpoints.",
			"Omit output_schema from UI launch requests, or spawn the worker from an agent session via POST /api/v3/sessions/spawn.",
		))
		return
	}
	// The thread a refusal is said in: one the caller reads.
	if err := h.deps.VerifyThreadLaunchAccess(request.Context(), actor, input.OriginThreadID); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	input.ThreadID = threadID
	res, err := h.deps.Launches.LaunchSession(request.Context(), actor, input)
	if err != nil {
		h.deps.RecordRepoApprovalRefusal(request.Context(), actor, input.Machine, input.Tool, input.CWD, err)
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusCreated, LaunchResultToJSON(res))
}

func (h *Handler) handleLaunchNewThreadSession(w http.ResponseWriter, r *http.Request) {
	var body newThreadLaunchBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.launchNewThreadSession(w, r, body.NewThread, launchapp.LaunchSessionInput{
		Starter:          body.Starter,
		ThreadID:         body.ThreadID,
		OriginThreadID:   body.OriginThreadID,
		Machine:          body.Machine,
		Tool:             body.Tool,
		Model:            body.Model,
		Level:            body.Level,
		ToolAccountID:    body.ToolAccountID,
		Role:             body.Role,
		Brief:            httpx.FirstNonEmpty(body.Brief, body.Instruction, body.Message),
		Repo:             httpx.FirstNonEmpty(body.Repository, body.Project, body.Repo),
		CWD:              httpx.FirstNonEmpty(body.Folder, body.CWD),
		Reasoning:        httpx.FirstNonEmpty(body.Reasoning, body.Effort),
		Isolation:        body.Isolation,
		PromptCacheTTL:   body.PromptCacheTTL,
		Confirm:          body.Confirm,
		ConfirmExhausted: body.ConfirmExhausted,
		ConfirmRunning:   body.ConfirmRunning,
		DocIDs:           body.DocIDs,
		DocReadOnly:      body.DocReadOnly || body.ReadOnly,
		ApprovedBy:       body.ApprovedBy,
		Because:          body.Because,
		OutputSchema:     body.OutputSchema,
	})
}

func (h *Handler) handleUILaunchNewThreadSession(writer http.ResponseWriter, request *http.Request) {
	var body uiNewThreadLaunchBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var newThread *newThreadBody
	if body.NewThread != nil {
		newThread = &newThreadBody{
			Subject:      body.NewThread.Subject,
			Goal:         body.NewThread.Goal,
			Participants: body.NewThread.Participants,
			Access:       body.NewThread.Access,
			TeamID:       body.NewThread.TeamID,
		}
	}
	h.launchNewThreadSession(writer, request, newThread, launchapp.LaunchSessionInput{
		Starter:          body.Starter,
		ThreadID:         body.ThreadID,
		OriginThreadID:   body.OriginThreadID,
		Machine:          body.Machine,
		Tool:             body.Tool,
		Model:            body.Model,
		Level:            body.Level,
		ToolAccountID:    body.ToolAccountID,
		Role:             body.Role,
		Brief:            body.Brief,
		Repo:             body.Repository,
		CWD:              body.Folder,
		Reasoning:        body.Reasoning,
		Isolation:        body.Isolation,
		PromptCacheTTL:   body.PromptCacheTTL,
		Confirm:          body.Confirm,
		ConfirmExhausted: body.ConfirmExhausted,
		ConfirmRunning:   body.ConfirmRunning,
		DocIDs:           body.DocIDs,
		DocReadOnly:      body.DocReadOnly,
		ApprovedBy:       body.ApprovedBy,
		Because:          body.Because,
		OutputSchema:     body.OutputSchema,
	})
}

func (h *Handler) launchNewThreadSession(writer http.ResponseWriter, request *http.Request, newThread *newThreadBody, input launchapp.LaunchSessionInput) {
	actor, _ := httpx.ActorFromContext(request.Context())
	if domain.HasJSONValue(input.OutputSchema) && strings.HasPrefix(request.URL.Path, "/api/v3/ui/") {
		httpx.WriteError(writer, request, h.deps.Logger, domain.Forbidden(
			domain.CodeTaskContractAgentOnly,
			"Ephemeral task contracts (output_schema) are reserved for agent sessions and are not available on UI endpoints.",
			"Omit output_schema from UI launch requests, or spawn the worker from an agent session via POST /api/v3/sessions/spawn.",
		))
		return
	}
	if input.ThreadID > 0 {
		if err := h.deps.VerifyThreadLaunchAccess(request.Context(), actor, input.ThreadID); err != nil {
			httpx.WriteError(writer, request, h.deps.Logger, err)
			return
		}
	}
	if newThread != nil {
		input.NewThread = &launchapp.NewThreadSpec{
			Subject:      newThread.Subject,
			Goal:         newThread.Goal,
			Participants: newThread.Participants,
			Access:       newThread.Access,
			TeamID:       newThread.TeamID,
		}
	}
	// The thread a refusal is said in: one the caller reads.
	if err := h.deps.VerifyThreadLaunchAccess(request.Context(), actor, input.OriginThreadID); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if input.Starter {
		if ref := h.checkStarterRequest(request, actor, input.ThreadID, newThread != nil, input.Repo, input.CWD); ref != nil {
			httpx.WriteError(writer, request, h.deps.Logger, ref)
			return
		}
	}
	res, err := h.deps.Launches.LaunchSession(request.Context(), actor, input)
	if err != nil {
		h.deps.RecordRepoApprovalRefusal(request.Context(), actor, input.Machine, input.Tool, input.CWD, err)
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusCreated, LaunchResultToJSON(res))
}

type terminateSessionResponseJSON = apiv3.TerminateSessionResponse

// handleTerminateSession is the public terminate route: its body carries `reason`, the
// closing comment, and no other field.
func (h *Handler) handleTerminateSession(w http.ResponseWriter, r *http.Request) {
	var body terminateBody
	h.serveTerminate(w, r, &body, func() string { return body.Reason }, func() bool { return false })
}

// handleUITerminateSession is the screens' terminate route: its body carries `comment`, the
// closing comment the human types, and no other field.
func (h *Handler) handleUITerminateSession(w http.ResponseWriter, r *http.Request) {
	var body uiTerminateBody
	h.serveTerminate(w, r, &body, func() string { return body.Comment }, func() bool { return body.ExpectHibernated })
}

// endSession ends the session: the orchestration service, unless a test replaces it.
func (h *Handler) endSession(ctx context.Context, actor domain.Actor, sessionID int64, reason string) (domain.Action, error) {
	if h.terminate != nil {
		return h.terminate(ctx, actor, sessionID, reason)
	}
	return h.deps.Launches.TerminateSession(ctx, actor, sessionID, reason)
}

// serveTerminate decodes the route's body into body and ends the session with the reason that
// reason returns from it.
func (h *Handler) serveTerminate(w http.ResponseWriter, r *http.Request, body any, reason func() string, expectHibernated func() bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := h.ResolveSessionPathID(r.Context(), actor, r.PathValue("session_id"))
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := httpx.DecodeJSON(w, r, body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	end := h.endSession
	if expectHibernated() {
		end = h.deps.Launches.TerminateHibernatedSession
	}
	act, err := end(r.Context(), actor, sessionID, reason())
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	mode := domain.TerminateModeProcess
	if len(act.Parameters) > 0 {
		var p struct {
			Mode string `json:"mode"`
		}
		if json.Unmarshal(act.Parameters, &p) == nil && domain.TerminateMode(p.Mode) == domain.TerminateModeAgoraOnly {
			mode = domain.TerminateModeAgoraOnly
		}
	}
	httpx.WriteJSON(w, http.StatusAccepted, terminateSessionResponseJSON{
		Action:    httpx.ActionToJSON(act),
		ActionID:  act.ID,
		SessionID: sessionID,
		Mode:      mode,
	})
}

// checkStarterRequest applies the starter folder rule of a launch: the person, from the
// interface, for the thread the launch opens, while the newcomer guide is still shown. The
// guide is read from the same place the screen reads it, so the two never disagree.
func (h *Handler) checkStarterRequest(r *http.Request, actor domain.Actor, threadID int64, newThread bool, repo, cwd string) *domain.Refusal {
	guideActive := h.deps.IsNewcomerGuideActive(r.Context(), actor)
	return domain.CheckStarterLaunch(domain.StarterLaunchRequest{
		FromInterface: strings.HasPrefix(r.URL.Path, "/api/v3/ui/") && actor.Kind != domain.ActorSession,
		NewThread:     newThread,
		ThreadID:      threadID,
		Repo:          repo,
		CWD:           cwd,
		GuideActive:   guideActive,
	})
}
