package ui

import (
	"errors"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type questionAnswerJSON struct {
	AnswerState *apiv3.QuestionAnswerState `json:"answer_state,omitempty"`
	RequestID   int64                      `json:"request_id"`
	Settled     *bool                      `json:"settled,omitempty"`
	ThreadID    int64                      `json:"thread_id"`
	Message     questionAnswerMessageJSON  `json:"message"`
	Request     questionAnswerRequestJSON  `json:"request"`
}

type questionAnswerMessageJSON struct {
	ID        int64              `json:"id"`
	ThreadID  int64              `json:"thread_id"`
	Kind      domain.MessageKind `json:"kind"`
	Author    string             `json:"author"`
	Content   string             `json:"content"`
	ReplyTo   int64              `json:"reply_to"`
	CreatedAt string             `json:"created_at"`
}

type questionAnswerRequestJSON struct {
	ID         int64  `json:"id"`
	AnsweredAt string `json:"answered_at"`
	Options    []int  `json:"options"`
	Text       string `json:"text"`
}

type questionCloseJSON struct {
	RequestID       int64                  `json:"request_id"`
	ThreadID        int64                  `json:"thread_id"`
	Withdrawal      questionWithdrawalJSON `json:"withdrawal"`
	SystemMessageID int64                  `json:"system_message_id"`
	Settled         *bool                  `json:"settled,omitempty"`

	AnswerState *apiv3.QuestionAnswerState `json:"answer_state,omitempty"`
}

type questionWithdrawalJSON struct {
	Reason      string `json:"reason"`
	WithdrawnAt string `json:"withdrawn_at"`
	WithdrawnBy string `json:"withdrawn_by"`
}

type questionRemindJSON struct {
	OK        bool   `json:"ok"`
	RequestID int64  `json:"request_id"`
	ThreadID  int64  `json:"thread_id"`
	RemindAt  string `json:"remind_at"`
}

func (h *Handler) handleUIAnswerQuestion(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body answerBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, errors.New("ui service not configured"))
		return
	}
	answerText := ""
	if body.Body != nil {
		answerText = *body.Body
	} else if body.Text != nil {
		answerText = *body.Text
	}

	res, err := h.deps.UI.AnswerUIQuestion(r.Context(), actor, uiapp.AnswerUIQuestionInput{
		RequestID:  body.RequestID,
		Options:    body.Options,
		AnswerText: answerText,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	h.PublishUIEvent(r.Context(), res.ThreadID, domain.LiveMessagePosted{
		ThreadID:  res.ThreadID,
		MessageID: res.ReplyMessageID,
	})
	h.WakeHibernatedThread(r.Context(), res.ThreadID)
	settled := res.Settled
	httpx.WriteJSON(w, http.StatusOK, questionAnswerJSON{
		AnswerState: res.AnswerState,
		RequestID:   res.RequestID,
		Settled:     &settled,
		ThreadID:    res.ThreadID,
		Message: questionAnswerMessageJSON{
			ID:        res.ReplyMessageID,
			ThreadID:  res.ThreadID,
			Kind:      domain.MessageKindMessage,
			Author:    res.AuthorHandle,
			Content:   res.Content,
			ReplyTo:   res.RequestID,
			CreatedAt: res.AnsweredAt.Format(time.RFC3339Nano),
		},
		Request: questionAnswerRequestJSON{
			ID:         res.RequestID,
			AnsweredAt: res.AnsweredAt.Format(time.RFC3339Nano),
			Options:    res.Options,
			Text:       res.AnswerText,
		},
	})
}

func (h *Handler) handleUICloseQuestion(w http.ResponseWriter, r *http.Request) {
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
	var body uiQuestionCloseBody
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeOptionalJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, errors.New("ui service not configured"))
		return
	}

	res, err := h.deps.UI.CloseUIQuestion(r.Context(), actor, reqID, body.Comment)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	h.PublishUIEvent(r.Context(), res.ThreadID, domain.LiveMessagePosted{
		ThreadID:  res.ThreadID,
		MessageID: res.SystemMessageID,
	})
	if res.AnswerState != nil {
		h.WakeHibernatedThread(r.Context(), res.ThreadID)
	}
	settled := res.Settled
	httpx.WriteJSON(w, http.StatusOK, questionCloseJSON{
		AnswerState: res.AnswerState,
		Settled:     &settled,
		RequestID:   res.RequestID,
		ThreadID:    res.ThreadID,
		Withdrawal: questionWithdrawalJSON{
			Reason:      res.Reason,
			WithdrawnAt: res.WithdrawnAt.Format(time.RFC3339Nano),
			WithdrawnBy: res.WithdrawnBy,
		},
		SystemMessageID: res.SystemMessageID,
	})
}

// handleUIRemindQuestion sets a "Remind me" time on a question card for the signed-in person.
func (h *Handler) handleUIRemindQuestion(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body remindQuestionBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, errors.New("ui service not configured"))
		return
	}
	res, err := h.deps.UI.RemindUIQuestion(r.Context(), actor, body.RequestID, body.Delay)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.PublishUIEvent(r.Context(), res.ThreadID, domain.LiveMessagePosted{
		ThreadID:  res.ThreadID,
		MessageID: res.SystemMessageID,
	})
	httpx.WriteJSON(w, http.StatusOK, questionRemindJSON{
		OK:        true,
		RequestID: res.RequestID,
		ThreadID:  res.ThreadID,
		RemindAt:  res.RemindAt.UTC().Format(time.RFC3339),
	})
}
