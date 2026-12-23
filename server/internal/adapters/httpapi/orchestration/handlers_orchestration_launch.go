package orchestration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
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
	var body struct {
		MergedOnMain  bool   `json:"merged_on_main"`
		MainBranch    string `json:"main_branch"`
		CommitsCount  int    `json:"commits_count"`
		CommandAccess bool   `json:"command_access"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Orchestration.RepositoryEndCheck(r.Context(), actor, sessionID, orchestrationapp.RepositoryEndCheckInput{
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
	var body struct {
		Reasoning string `json:"reasoning"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	act, err := h.deps.Orchestration.SetSessionEffort(r.Context(), actor, sessionID, body.Reasoning)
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
	var body struct {
		Reason string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	act, sid, err := h.deps.Orchestration.TerminateLaunchAction(r.Context(), actor, actionID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resp := terminateLaunchActionResponseJSON{
		Action:   ActionToJSON(act),
		ActionID: act.ID,
		Launch:   actionID,
	}
	if sid != nil {
		resp.SessionID = sid
	}
	httpx.WriteJSON(w, http.StatusAccepted, resp)
}

func ReconnectStreamToJSON(rs domain.ReconnectStream) apiv3.ReconnectStream {
	return apiv3.ReconnectStream{
		ID:           rs.ID,
		MachineID:    rs.MachineID,
		Tool:         rs.Tool,
		Step:         apiv3.ReconnectStep(rs.Step),
		URL:          httpx.NullableStrPtr(rs.URL),
		UserCode:     httpx.NullableStrPtr(rs.UserCode),
		AwaitingCode: rs.AwaitingCode,
		Code:         httpx.NullableStrPtr(rs.Code),
		Message:      httpx.NullableStrPtr(rs.Message),
		CreatedAt:    rs.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:    rs.UpdatedAt.UTC().Format(time.RFC3339Nano),
		FinishedAt:   httpx.NullableTimeStr(rs.FinishedAt),
	}
}

func (h *Handler) handleLaunchThreadSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.VerifyThreadLaunchAccess(r.Context(), actor, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		OriginThreadID   int64           `json:"origin_thread_id"`
		Machine          string          `json:"machine"`
		Tool             string          `json:"tool"`
		Model            string          `json:"model"`
		Level            string          `json:"level"`
		Role             string          `json:"role"`
		Brief            string          `json:"brief"`
		Instruction      string          `json:"instruction"`
		Message          string          `json:"message"`
		Repo             string          `json:"repo"`
		Repository       string          `json:"repository"`
		Project          string          `json:"project"`
		CWD              string          `json:"cwd"`
		Folder           string          `json:"folder"`
		Reasoning        string          `json:"reasoning"`
		Effort           string          `json:"effort"`
		Isolation        string          `json:"isolation"`
		Confirm          bool            `json:"confirm"`
		ConfirmExhausted bool            `json:"confirm_exhausted"`
		ConfirmRunning   bool            `json:"confirm_running"`
		DocIDs           []int64         `json:"doc_ids"`
		DocReadOnly      bool            `json:"doc_readonly"`
		ReadOnly         bool            `json:"readonly"`
		ApprovedBy       int64           `json:"approved_by"`
		Because          string          `json:"because"`
		OutputSchema     json.RawMessage `json:"output_schema"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if domain.HasJSONValue(body.OutputSchema) && strings.HasPrefix(r.URL.Path, "/api/v3/ui/") {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			domain.CodeTaskContractAgentOnly,
			"Ephemeral task contracts (output_schema) are reserved for agent sessions and are not available on UI endpoints.",
			"Omit output_schema from UI launch requests, or spawn the worker from an agent session via POST /api/v3/sessions/spawn.",
		))
		return
	}
	// The thread a refusal is said in: one the caller reads.
	if err := h.deps.VerifyThreadLaunchAccess(r.Context(), actor, body.OriginThreadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	reqRepo := httpx.FirstNonEmpty(body.Repository, body.Project, body.Repo)
	reqCWD := httpx.FirstNonEmpty(body.Folder, body.CWD)
	res, err := h.deps.Orchestration.LaunchSession(r.Context(), actor, orchestrationapp.LaunchSessionInput{
		ThreadID:         threadID,
		OriginThreadID:   body.OriginThreadID,
		Machine:          body.Machine,
		Tool:             body.Tool,
		Model:            body.Model,
		Level:            body.Level,
		Role:             body.Role,
		Brief:            httpx.FirstNonEmpty(body.Brief, body.Instruction, body.Message),
		Repo:             reqRepo,
		CWD:              reqCWD,
		Reasoning:        httpx.FirstNonEmpty(body.Reasoning, body.Effort),
		Isolation:        body.Isolation,
		Confirm:          body.Confirm,
		ConfirmExhausted: body.ConfirmExhausted,
		ConfirmRunning:   body.ConfirmRunning,
		DocIDs:           body.DocIDs,
		DocReadOnly:      body.DocReadOnly || body.ReadOnly,
		ApprovedBy:       body.ApprovedBy,
		Because:          body.Because,
		OutputSchema:     body.OutputSchema,
	})
	if err != nil {
		h.deps.RecordRepoApprovalRefusal(r.Context(), actor, body.Machine, body.Tool, reqRepo, reqCWD, err)
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, LaunchResultToJSON(res))
}

func (h *Handler) handleLaunchNewThreadSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body struct {
		ThreadID         int64           `json:"thread_id"`
		OriginThreadID   int64           `json:"origin_thread_id"`
		Machine          string          `json:"machine"`
		Tool             string          `json:"tool"`
		Model            string          `json:"model"`
		Level            string          `json:"level"`
		Role             string          `json:"role"`
		Brief            string          `json:"brief"`
		Instruction      string          `json:"instruction"`
		Message          string          `json:"message"`
		Repo             string          `json:"repo"`
		Repository       string          `json:"repository"`
		Project          string          `json:"project"`
		CWD              string          `json:"cwd"`
		Folder           string          `json:"folder"`
		Starter          bool            `json:"starter"`
		Reasoning        string          `json:"reasoning"`
		Effort           string          `json:"effort"`
		Isolation        string          `json:"isolation"`
		Confirm          bool            `json:"confirm"`
		ConfirmExhausted bool            `json:"confirm_exhausted"`
		ConfirmRunning   bool            `json:"confirm_running"`
		DocIDs           []int64         `json:"doc_ids"`
		DocReadOnly      bool            `json:"doc_readonly"`
		ReadOnly         bool            `json:"readonly"`
		ApprovedBy       int64           `json:"approved_by"`
		Because          string          `json:"because"`
		OutputSchema     json.RawMessage `json:"output_schema"`
		NewThread        *struct {
			Subject      string   `json:"subject"`
			Goal         string   `json:"goal"`
			Participants []string `json:"participants"`
			Access       string   `json:"access"`
			TeamID       *int64   `json:"team_id"`
		} `json:"new_thread"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if domain.HasJSONValue(body.OutputSchema) && strings.HasPrefix(r.URL.Path, "/api/v3/ui/") {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			domain.CodeTaskContractAgentOnly,
			"Ephemeral task contracts (output_schema) are reserved for agent sessions and are not available on UI endpoints.",
			"Omit output_schema from UI launch requests, or spawn the worker from an agent session via POST /api/v3/sessions/spawn.",
		))
		return
	}
	if body.ThreadID > 0 {
		if err := h.deps.VerifyThreadLaunchAccess(r.Context(), actor, body.ThreadID); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	var spec *orchestrationapp.NewThreadSpec
	if body.NewThread != nil {
		spec = &orchestrationapp.NewThreadSpec{
			Subject:      body.NewThread.Subject,
			Goal:         body.NewThread.Goal,
			Participants: body.NewThread.Participants,
			Access:       body.NewThread.Access,
			TeamID:       body.NewThread.TeamID,
		}
	}
	// The thread a refusal is said in: one the caller reads.
	if err := h.deps.VerifyThreadLaunchAccess(r.Context(), actor, body.OriginThreadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	reqRepo := httpx.FirstNonEmpty(body.Repository, body.Project, body.Repo)
	reqCWD := httpx.FirstNonEmpty(body.Folder, body.CWD)
	if body.Starter {
		if ref := h.checkStarterRequest(r, actor, body.ThreadID, body.NewThread != nil, reqRepo, reqCWD); ref != nil {
			httpx.WriteError(w, r, h.deps.Logger, ref)
			return
		}
	}
	res, err := h.deps.Orchestration.LaunchSession(r.Context(), actor, orchestrationapp.LaunchSessionInput{
		Starter:          body.Starter,
		ThreadID:         body.ThreadID,
		OriginThreadID:   body.OriginThreadID,
		NewThread:        spec,
		Machine:          body.Machine,
		Tool:             body.Tool,
		Model:            body.Model,
		Level:            body.Level,
		Role:             body.Role,
		Brief:            httpx.FirstNonEmpty(body.Brief, body.Instruction, body.Message),
		Repo:             reqRepo,
		CWD:              reqCWD,
		Reasoning:        httpx.FirstNonEmpty(body.Reasoning, body.Effort),
		Isolation:        body.Isolation,
		Confirm:          body.Confirm,
		ConfirmExhausted: body.ConfirmExhausted,
		ConfirmRunning:   body.ConfirmRunning,
		DocIDs:           body.DocIDs,
		DocReadOnly:      body.DocReadOnly || body.ReadOnly,
		ApprovedBy:       body.ApprovedBy,
		Because:          body.Because,
		OutputSchema:     body.OutputSchema,
	})
	if err != nil {
		h.deps.RecordRepoApprovalRefusal(r.Context(), actor, body.Machine, body.Tool, reqRepo, reqCWD, err)
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, LaunchResultToJSON(res))
}

type deliverTaskResponseJSON = apiv3.DeliverTaskResponse

func (h *Handler) handleDeliverTask(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body struct {
		ThreadID int64           `json:"thread_id"`
		Output   json.RawMessage `json:"output"`
		Blocked  string          `json:"blocked"`
		Summary  string          `json:"summary"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Orchestration.DeliverTask(r.Context(), actor, orchestrationapp.DeliverTaskInput{
		ThreadID: body.ThreadID,
		Output:   body.Output,
		Blocked:  body.Blocked,
		Summary:  body.Summary,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resp := deliverTaskResponseJSON{
		Status:    domain.TaskDeliveryStatus(res.Status),
		ThreadID:  res.ThreadID,
		MessageID: res.Message.ID,
		Message:   httpx.MessageToJSON(res.Message, actor),
	}
	if res.Termination.ID > 0 {
		term := ActionToJSON(res.Termination)
		resp.Termination = &term
		termID := res.Termination.ID
		resp.TerminationActionID = &termID
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

type terminateSessionResponseJSON = apiv3.TerminateSessionResponse

// terminateBody is the body of a terminate. Each route reads one field only: `reason` on the
// public route, `comment` (the closing comment the human types) on the screens' route.
type terminateBody struct {
	Reason  string `json:"reason"`
	Comment string `json:"comment"`
}

// handleTerminateSession is the public terminate route: its closing comment is `reason`.
func (h *Handler) handleTerminateSession(w http.ResponseWriter, r *http.Request) {
	h.serveTerminate(w, r, func(b terminateBody) string { return b.Reason })
}

// handleUITerminateSession is the screens' terminate route: its closing comment is `comment`.
func (h *Handler) handleUITerminateSession(w http.ResponseWriter, r *http.Request) {
	h.serveTerminate(w, r, func(b terminateBody) string { return b.Comment })
}

// endSession ends the session: the orchestration service, unless a test replaces it.
func (h *Handler) endSession(ctx context.Context, actor domain.Actor, sessionID int64, reason string) (domain.Action, error) {
	if h.terminate != nil {
		return h.terminate(ctx, actor, sessionID, reason)
	}
	return h.deps.Orchestration.TerminateSession(ctx, actor, sessionID, reason)
}

func (h *Handler) serveTerminate(w http.ResponseWriter, r *http.Request, reasonOf func(terminateBody) string) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := h.ResolveSessionPathID(r.Context(), actor, r.PathValue("session_id"))
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body terminateBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	act, err := h.endSession(r.Context(), actor, sessionID, reasonOf(body))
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
		Action:    ActionToJSON(act),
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
