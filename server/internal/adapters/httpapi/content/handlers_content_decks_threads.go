package content

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleAttachDeck(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	docID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body attachDeckBody
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	targetThreadID := threadID
	if body.TargetThreadID != nil && *body.TargetThreadID > 0 {
		resolvedID, err := h.deps.Content.ResolveDeckIDInThread(r.Context(), actor, threadID, docID)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		docID = resolvedID
		targetThreadID = *body.TargetThreadID
	}
	accessMode := body.AccessMode
	if body.ReadOnly && strings.TrimSpace(accessMode) == "" {
		accessMode = domain.DeckAccessModeRead
	}
	res, err := h.deps.Content.AttachDeck(r.Context(), actor, targetThreadID, docID, contentapp.AttachDeckOptions{
		AccessMode: accessMode,
		Confirm:    body.Confirm,
		Audience:   body.Audience,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.MessageID > 0 {
		h.deps.PublishThreadMessageWakeup(r.Context(), targetThreadID, res.MessageID, domain.MessageKindSystem)
	}
	links, err := h.deps.Content.ListDeckThreads(r.Context(), actor, targetThreadID, res.DeckID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	attachedJSON, attachedCount := DeckThreadLinksToJSON(links)
	status := http.StatusCreated
	if res.AlreadyAttached {
		status = http.StatusOK
	}
	httpx.WriteJSON(w, status, deckAttachResponse{
		DocumentID:          res.DeckID,
		DeckID:              res.DeckID,
		Title:               res.Title,
		OriginThreadID:      res.OriginThreadID,
		TargetThreadID:      res.TargetThreadID,
		AccessMode:          domain.DeckAccessMode(res.AccessMode),
		EffectiveAccessMode: domain.DeckAccessMode(res.EffectiveAccessMode),
		Audience:            domain.DocumentAudience(res.Audience),
		Already:             res.AlreadyAttached,
		MessageID:           res.MessageID,
		AttachedThreads:     attachedJSON,
		AttachedCount:       attachedCount,
	})
}

func (h *Handler) handleDetachDeck(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	docID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body uiDetachDeckBody
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	targetThreadID := threadID
	if body.TargetThreadID != nil && *body.TargetThreadID > 0 {
		resolvedID, err := h.deps.Content.ResolveDeckIDInThread(r.Context(), actor, threadID, docID)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		docID = resolvedID
		targetThreadID = *body.TargetThreadID
	}
	res, err := h.deps.Content.DetachDeck(r.Context(), actor, targetThreadID, docID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.MessageID > 0 {
		h.deps.PublishThreadMessageWakeup(r.Context(), targetThreadID, res.MessageID, domain.MessageKindSystem)
	}
	httpx.WriteJSON(w, http.StatusOK, deckDetachResponse{
		DocumentID:     res.DeckID,
		DeckID:         res.DeckID,
		Title:          res.Title,
		OriginThreadID: res.OriginThreadID,
		TargetThreadID: res.TargetThreadID,
		Detached:       true,
		MessageID:      res.MessageID,
	})
}

func (h *Handler) handleListDeckThreads(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	docID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	links, err := h.deps.Content.ListDeckThreads(r.Context(), actor, threadID, docID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	allJSON := make([]DeckThreadLinkResponse, 0, len(links))
	var resolvedDeckID, originThreadID int64
	for _, l := range links {
		if resolvedDeckID == 0 {
			resolvedDeckID = l.DeckID
		}
		if l.IsOrigin {
			originThreadID = l.ThreadID
		}
		allJSON = append(allJSON, httpx.DeckThreadLinkToJSON(l))
	}
	if resolvedDeckID == 0 {
		resolvedDeckID = docID
	}
	attachedJSON, attachedCount := DeckThreadLinksToJSON(links)
	httpx.WriteJSON(w, http.StatusOK, deckThreadsResponse{
		DocumentID:      resolvedDeckID,
		OriginThreadID:  originThreadID,
		Threads:         allJSON,
		AttachedThreads: attachedJSON,
		AttachedCount:   attachedCount,
	})
}

// deckAttachmentPath is the thread, deck and attached thread an access mode is set on.
type deckAttachmentPath struct {
	threadID       int64
	docID          int64
	targetThreadID int64
}

// parseDeckAttachmentPath reads the path before the body, as the public route always did.
func (h *Handler) parseDeckAttachmentPath(writer http.ResponseWriter, request *http.Request) (deckAttachmentPath, bool) {
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return deckAttachmentPath{}, false
	}
	docID, err := httpx.ParsePositiveID(request.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return deckAttachmentPath{}, false
	}
	targetThreadID, err := httpx.ParsePositiveID(request.PathValue("target_thread_id"), "target_thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return deckAttachmentPath{}, false
	}
	return deckAttachmentPath{threadID: threadID, docID: docID, targetThreadID: targetThreadID}, true
}

func (h *Handler) handleSetDeckAttachmentAccessMode(w http.ResponseWriter, r *http.Request) {
	path, ok := h.parseDeckAttachmentPath(w, r)
	if !ok {
		return
	}
	var body struct {
		AccessMode string `json:"access_mode"`
		ReadOnly   *bool  `json:"readonly"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	accessMode := strings.TrimSpace(body.AccessMode)
	if accessMode == "" && body.ReadOnly != nil {
		if *body.ReadOnly {
			accessMode = domain.DeckAccessModeRead
		} else {
			accessMode = domain.DeckAccessModeEdit
		}
	}
	h.setDeckAttachmentAccessMode(w, r, path, accessMode)
}

func (h *Handler) handleUISetDeckAttachmentAccessMode(writer http.ResponseWriter, request *http.Request) {
	path, ok := h.parseDeckAttachmentPath(writer, request)
	if !ok {
		return
	}
	var body struct {
		AccessMode string `json:"access_mode"`
	}
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	h.setDeckAttachmentAccessMode(writer, request, path, strings.TrimSpace(body.AccessMode))
}

func (h *Handler) setDeckAttachmentAccessMode(writer http.ResponseWriter, request *http.Request, path deckAttachmentPath, accessMode string) {
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, docID, targetThreadID := path.threadID, path.docID, path.targetThreadID
	if accessMode == "" {
		httpx.WriteError(writer, request, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Field 'access_mode' is required.",
			"Provide access_mode ('edit' or 'read') or readonly (boolean).",
			apiv3.FieldProblem{Name: "access_mode", Problem: "must be 'edit' or 'read'"},
		))
		return
	}
	res, err := h.deps.Content.SetDeckAttachmentAccessMode(request.Context(), actor, threadID, docID, targetThreadID, accessMode)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if res.MessageID > 0 {
		h.deps.PublishThreadMessageWakeup(request.Context(), targetThreadID, res.MessageID, domain.MessageKindSystem)
	}
	httpx.WriteJSON(writer, http.StatusOK, deckAccessModeResponse{
		DocumentID:          res.DeckID,
		DeckID:              res.DeckID,
		Title:               res.Title,
		OriginThreadID:      res.OriginThreadID,
		TargetThreadID:      res.TargetThreadID,
		AccessMode:          domain.DeckAccessMode(res.AccessMode),
		EffectiveAccessMode: domain.DeckAccessMode(res.EffectiveAccessMode),
		Changed:             res.Changed,
		MessageID:           res.MessageID,
	})
}
