package messaging

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// decisionCreatedResponse is a decision just recorded. Fields follow the
// sorted JSON names, the order the former map encoder used.
type decisionCreatedResponse struct {
	Author      string                `json:"author"`
	CreatedAt   string                `json:"created_at"`
	ID          int64                 `json:"id"`
	Kind        domain.DecisionKind   `json:"kind"`
	MessageID   *int64                `json:"message_id"`
	SaidBy      *decisionHumanSpeaker `json:"said_by"`
	SaidByHuman bool                  `json:"said_by_human"`
	Text        string                `json:"text"`
	ThreadID    int64                 `json:"thread_id"`
}

// decisionHumanSpeaker is the human a decision is attributed to.
type decisionHumanSpeaker struct {
	Handle string `json:"handle"`
	ID     int64  `json:"id"`
	Name   string `json:"name"`
}

// decisionRequest is the body of a decision creation call.
type decisionRequest struct {
	Text        string `json:"text"`
	SaidByHuman bool   `json:"said_by_human"`
	SaidBy      string `json:"said_by"`
	MessageID   *int64 `json:"message_id"`
}

func (h *Handler) HandleCreateDecision(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if !h.requireMessagingService(w, r) {
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body decisionRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	text := strings.TrimSpace(body.Text)
	if text == "" || utf8.RuneCountInString(text) > 500 {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Decision text must be between 1 and 500 characters.",
			"Provide a concise decision text.",
			apiv3.FieldProblem{Name: "text", Problem: "must be 1..500 characters"},
		))
		return
	}
	th, err := h.deps.LoadThreadForAction(r.Context(), actor, threadID, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := messagingapp.CheckDecisionThreadState(th, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actorAgentID, actorSessionID, authorName, err := h.deps.LookupActionActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.CreateDecisionParity(r.Context(), actor, th, messagingapp.CreateDecisionParityInput{
		ThreadID:       threadID,
		Text:           text,
		SaidByHuman:    body.SaidByHuman,
		SaidBy:         body.SaidBy,
		MessageID:      body.MessageID,
		ActorAgentID:   actorAgentID,
		ActorSessionID: actorSessionID,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var speaker *decisionHumanSpeaker
	if res.Speaker != nil {
		speaker = &decisionHumanSpeaker{
			Handle: res.Speaker.Handle,
			ID:     res.Speaker.ID,
			Name:   res.Speaker.Name,
		}
	}
	httpx.WriteJSON(w, http.StatusCreated, decisionCreatedResponse{
		Author:      authorName,
		CreatedAt:   res.CreatedAt.Format(time.RFC3339Nano),
		ID:          res.ID,
		Kind:        domain.DecisionKindDecision,
		MessageID:   body.MessageID,
		SaidBy:      speaker,
		SaidByHuman: res.SaidByHuman,
		Text:        text,
		ThreadID:    threadID,
	})
}
