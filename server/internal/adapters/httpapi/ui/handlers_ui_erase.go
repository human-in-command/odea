package ui

import (
	"context"
	"errors"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func threadSummaryFromMeta(th ThreadMeta) domain.ThreadSummary {
	return domain.ThreadSummary{
		ID:          th.ID,
		OwnerUserID: th.OwnerUserID,
		TeamID:      th.TeamID,
		Subject:     th.Subject,
		State:       th.State,
	}
}

func (h *Handler) parseUIEraseRequest(w http.ResponseWriter, r *http.Request, idParam string, body any, reason func() string) (domain.Actor, domain.ThreadSummary, int64, string, bool) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return domain.Actor{}, domain.ThreadSummary{}, 0, "", false
	}
	if !h.EnsureUIService(w, r) {
		return domain.Actor{}, domain.ThreadSummary{}, 0, "", false
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return domain.Actor{}, domain.ThreadSummary{}, 0, "", false
	}
	targetID, err := httpx.ParsePositiveID(r.PathValue(idParam), idParam)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return domain.Actor{}, domain.ThreadSummary{}, 0, "", false
	}
	if err := decodeJSONBody(r, body); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return domain.Actor{}, domain.ThreadSummary{}, 0, "", false
	}
	if _, err := h.deps.UI.ValidateEraseReason(reason()); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return domain.Actor{}, domain.ThreadSummary{}, 0, "", false
	}
	th, err := h.LoadVisibleThread(r.Context(), actor.UserID, threadID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return domain.Actor{}, domain.ThreadSummary{}, 0, "", false
	}
	return actor, threadSummaryFromMeta(th), targetID, reason(), true
}

// requireDocumentEditor answers the refusal itself and reports false.
func (h *Handler) requireDocumentEditor(w http.ResponseWriter, r *http.Request, actor domain.Actor, threadID int64) bool {
	if h.deps.ContentActions == nil {
		httpx.WriteError(w, r, h.deps.Logger, errors.New("content service not configured"))
		return false
	}
	if err := h.deps.ContentActions.RequireDocumentEditor(r.Context(), actor, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return false
	}
	return true
}

// --- 1. UI Erase handlers (documents, attachments, messages) ---

type eraseDocumentJSON struct {
	ID       int64  `json:"id"`
	ThreadID int64  `json:"thread_id"`
	Title    string `json:"title"`
	Deleted  bool   `json:"deleted"`
}

type eraseAttachmentJSON struct {
	ID          int64  `json:"id"`
	ThreadID    int64  `json:"thread_id"`
	Name        string `json:"name"`
	Deleted     bool   `json:"deleted"`
	FileRemoved bool   `json:"file_removed"`
}

// EraseMessageJSON is the response of POST /api/v3/ui/threads/{thread_id}/messages/{message_id}/erase.
type EraseMessageJSON struct {
	ID             int64              `json:"id"`
	ThreadID       int64              `json:"thread_id"`
	Kind           domain.MessageKind `json:"kind"`
	Content        string             `json:"content"`
	Summary        *string            `json:"summary"`
	ReplyTo        *int64             `json:"reply_to"`
	CreatedAt      string             `json:"created_at"`
	Deleted        bool               `json:"deleted"`
	DeletedAt      *string            `json:"deleted_at"`
	DeletedBy      *string            `json:"deleted_by"`
	DeletedReason  *string            `json:"deleted_reason"`
	Hidden         bool               `json:"hidden"`
	HiddenAt       *string            `json:"hidden_at"`
	HiddenBy       *string            `json:"hidden_by"`
	AlreadyDeleted bool               `json:"already_deleted"`
}

func (h *Handler) handleUIEraseDocument(w http.ResponseWriter, r *http.Request) {
	var body eraseBody
	actor, th, docID, rawReason, ok := h.parseUIEraseRequest(w, r, "document_id", &body, func() string { return body.Reason })
	if !ok {
		return
	}
	if !h.requireDocumentEditor(w, r, actor, th.ID) {
		return
	}
	res, err := h.deps.UI.EraseDocument(r.Context(), actor, th, docID, rawReason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	for _, n := range res.AttachedNotices {
		h.PublishThreadMessageWakeup(r.Context(), n.ThreadID, n.MessageID, domain.MessageKindSystem)
	}
	httpx.WriteJSON(w, http.StatusOK, eraseDocumentJSON{
		ID:       res.ID,
		ThreadID: res.ThreadID,
		Title:    res.Title,
		Deleted:  true,
	})
}

func (h *Handler) handleUIEraseAttachment(w http.ResponseWriter, r *http.Request) {
	var body eraseBody
	actor, th, attID, rawReason, ok := h.parseUIEraseRequest(w, r, "attachment_id", &body, func() string { return body.Reason })
	if !ok {
		return
	}
	if !h.requireDocumentEditor(w, r, actor, th.ID) {
		return
	}
	var removeBlob func(context.Context, string) error
	if h.deps.ContentActions != nil {
		removeBlob = h.deps.ContentActions.DeleteObject
	}
	res, err := h.deps.UI.EraseAttachment(r.Context(), actor, th, attID, rawReason, removeBlob)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.SHA256Hex != "" && h.deps.ThumbCache != nil {
		h.deps.ThumbCache.PurgePrefix(res.SHA256Hex + ":")
	}

	httpx.WriteJSON(w, http.StatusOK, eraseAttachmentJSON{
		ID:          attID,
		ThreadID:    th.ID,
		Name:        res.Name,
		Deleted:     true,
		FileRemoved: res.FileRemoved,
	})
}

func (h *Handler) handleUIEraseMessage(w http.ResponseWriter, r *http.Request) {
	var body messageEraseBody
	actor, th, messageID, rawReason, ok := h.parseUIEraseRequest(w, r, "message_id", &body, func() string { return body.Reason })
	if !ok {
		return
	}
	res, err := h.deps.UI.EraseMessage(r.Context(), actor, th, messageID, rawReason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, EraseMessageJSON{
		ID:             res.ID,
		ThreadID:       res.ThreadID,
		Kind:           domain.MessageKind(res.Kind),
		Content:        "",
		Summary:        nil,
		ReplyTo:        res.ReplyTo,
		CreatedAt:      res.CreatedAt.UTC().Format(time.RFC3339Nano),
		Deleted:        true,
		DeletedAt:      httpx.NullableTimeStr(res.DeletedAt),
		DeletedBy:      res.DeletedBy,
		DeletedReason:  res.DeletedReason,
		Hidden:         res.Hidden,
		HiddenAt:       httpx.NullableTimeStr(res.HiddenAt),
		HiddenBy:       res.HiddenBy,
		AlreadyDeleted: res.AlreadyDeleted,
	})
}
