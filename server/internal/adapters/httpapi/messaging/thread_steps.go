package messaging

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleReplaceThreadSteps(writer http.ResponseWriter, request *http.Request) {
	actor, _ := httpx.ActorFromContext(request.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(writer, request, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if h.deps.Messaging == nil {
		httpx.WriteError(writer, request, h.deps.Logger, fmt.Errorf("messaging service not configured"))
		return
	}
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body replaceThreadStepsBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if body.Steps == nil {
		httpx.WriteError(writer, request, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"The steps list is required.",
			"Provide a steps array (empty array to clear all steps).",
			apiv3.FieldProblem{Name: "steps", Problem: "is required"},
		))
		return
	}
	inputs := make([]domain.ThreadStepInput, len(body.Steps))
	for i, item := range body.Steps {
		inputs[i] = domain.ThreadStepInput{
			ID:     item.ID,
			Body:   item.Body,
			Status: item.Status,
		}
	}

	res, err := h.deps.Messaging.ReplaceThreadSteps(request.Context(), actor, messagingapp.ReplaceThreadStepsInput{
		ThreadID: threadID,
		Version:  body.Version,
		Steps:    inputs,
	})
	if err != nil {
		var staleErr *domain.StaleThreadStepsError
		if errors.As(err, &staleErr) {
			agentsMap := h.lookupStepAgents(request.Context(), actor.UserID, staleErr.CurrentSteps)
			rendered := domain.ThreadStepsToWire(staleErr.CurrentSteps, stepAddedByForViewer(actor.UserID, agentsMap))
			httpx.WriteError(writer, request, h.deps.Logger, domain.StaleThreadStepsVersion(staleErr.CurrentVersion, rendered))
			return
		}
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}

	now := h.deps.Clock.Now().UTC()
	agentsMap := h.lookupStepAgents(request.Context(), actor.UserID, res.Steps)
	view := renderThreadStepsView(actor.UserID, res.Steps, agentsMap, actor.Kind == domain.ActorSession, now)
	httpx.WriteJSON(writer, http.StatusOK, apiv3.ReplaceThreadStepsResponse{
		Steps:            view,
		SystemMessageIDs: res.SystemMessageIDs,
		ThreadID:         res.ThreadID,
	})
}

func (h *Handler) lookupStepAgents(ctx context.Context, viewerUserID int64, steps []domain.ThreadStep) map[int64]httpx.AgentIdentityRow {
	if h.reads() == nil || len(steps) == 0 {
		return nil
	}
	ids := make(map[int64]struct{}, len(steps))
	for _, step := range steps {
		if step.AddedBy > 0 {
			ids[step.AddedBy] = struct{}{}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	agentsMap, _ := h.reads().LookupAgentIdentities(ctx, viewerUserID, httpx.Int64Keys(ids), nil)
	return agentsMap
}

func stepAddedByForViewer(viewerUserID int64, agentsMap map[int64]httpx.AgentIdentityRow) func(int64) *string {
	return func(agentID int64) *string {
		if agentID <= 0 || len(agentsMap) == 0 {
			return nil
		}
		ident, ok := agentsMap[agentID]
		if !ok {
			return nil
		}
		if httpx.IsForeignOwner(viewerUserID, ident.OwnerUserID) && !httpx.IsHumanAgentType(ident.AgentType) {
			return httpx.PtrOf(ident.PublicNameForForeign())
		}
		return httpx.NullableStrPtr(ident.Handle)
	}
}

func renderThreadStepsView(
	viewerUserID int64,
	steps []domain.ThreadStep,
	agentsMap map[int64]httpx.AgentIdentityRow,
	hasWorkingSession bool,
	now time.Time,
) apiv3.ThreadSteps {
	view := domain.BuildThreadStepsView(steps, hasWorkingSession, now)
	mask := stepAddedByForViewer(viewerUserID, agentsMap)
	return apiv3.ThreadSteps{
		HiddenDone: view.HiddenDone,
		Items:      domain.ThreadStepsToWire(view.Items, mask),
		Stale:      view.Stale,
		UpdatedAt:  httpx.NullableTimeStr(view.UpdatedAt),
		Version:    view.Version,
		Visible:    domain.ThreadStepsToWire(view.Visible, mask),
	}
}

func threadHasWorkingSession(threadState string, parts []threadDetailParticipantResponse) bool {
	if threadState != domain.ThreadStateOpen {
		return false
	}
	for _, p := range parts {
		if p.SessionID == nil {
			continue
		}
		inTurn := p.InTurn != nil && *p.InTurn
		var state domain.SessionState
		if p.State != nil {
			state = *p.State
		}
		if domain.SessionWorkingForSteps(state, inTurn) {
			return true
		}
	}
	return false
}
