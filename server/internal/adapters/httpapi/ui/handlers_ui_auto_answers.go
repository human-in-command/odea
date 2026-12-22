package ui

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// autoAnswerOperator admits the signed-in person only: never an agent or a guest.
func (h *Handler) autoAnswerOperator(r *http.Request) (domain.Actor, error) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		return actor, err
	}
	if h.deps.UI == nil {
		return actor, errors.New("ui service not configured")
	}
	return actor, nil
}

func (h *Handler) autoAnswerRequest(r *http.Request) (domain.Actor, int64, error) {
	actor, err := h.autoAnswerOperator(r)
	if err != nil {
		return actor, 0, err
	}
	id, err := httpx.ParsePositiveID(r.PathValue("request_id"), "request_id")
	return actor, id, err
}

func (h *Handler) writeAutoAnswerSettings(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
	res, err := h.deps.UI.AutoAnswerSettings(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) handleUIGetAutoAnswers(w http.ResponseWriter, r *http.Request) {
	actor, err := h.autoAnswerOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.writeAutoAnswerSettings(w, r, actor)
}

func (h *Handler) handleUISetAutoAnswers(w http.ResponseWriter, r *http.Request) {
	actor, err := h.autoAnswerOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body apiv3.AutoAnswerSettingsRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.UI.SetAutoAnswerThreshold(r.Context(), actor, body.Threshold); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.writeAutoAnswerSettings(w, r, actor)
}

func (h *Handler) handleUIHoldQuestion(w http.ResponseWriter, r *http.Request) {
	actor, id, err := h.autoAnswerRequest(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.UI.HoldUIQuestion(r.Context(), actor, id)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) handleUICorrectionFacts(w http.ResponseWriter, r *http.Request) {
	actor, id, err := h.autoAnswerRequest(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.UI.AutoAnswerCorrectionFacts(r.Context(), actor, id)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) handleUICorrectAutoAnswer(w http.ResponseWriter, r *http.Request) {
	actor, id, err := h.autoAnswerRequest(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body apiv3.AutoAnswerCorrectionRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.UI.CorrectAutoAnswer(r.Context(), actor, id, body)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.PublishUIEvent(r.Context(), "message.created", res.ThreadID, messageCreatedEventJSON{
		ThreadID:  res.ThreadID,
		MessageID: res.MessageID,
	})
	// The correction is the person speaking: it wakes the thread like any answer.
	h.WakeHibernatedThread(r.Context(), res.ThreadID)
	httpx.WriteJSON(w, http.StatusOK, apiv3.AutoAnswerCorrectionResponse{
		MessageID: res.MessageID,
		RequestID: res.RequestID,
		Status:    apiv3.AutoAnswerStatusCorrected,
		ThreadID:  res.ThreadID,
	})
}

// markAutoDepartures gives each question about to be answered automatically its
// departure time, and returns how many there are. A failed read marks none.
func (h *Handler) markAutoDepartures(ctx context.Context, questions []ForYouQuestionJSON) int {
	if h.deps.UI == nil || len(questions) == 0 {
		return 0
	}
	ids := make([]int64, len(questions))
	for i, q := range questions {
		ids[i] = q.RequestID
	}
	departures, err := h.deps.UI.AutoAnswerDepartures(ctx, ids, h.deps.AutoAnswerNotBefore)
	if err != nil {
		logger := h.deps.Logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.Warn("read automatic answer departures failed", slog.String("error", err.Error()))
		return 0
	}
	marked := 0
	for i := range questions {
		if at, ok := departures[questions[i].RequestID]; ok {
			s := at.UTC().Format(time.RFC3339)
			questions[i].AutoDepartsAt = &s
			marked++
		}
	}
	return marked
}
