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
	var body struct {
		TargetThreadID *int64 `json:"target_thread_id"`
		AccessMode     string `json:"access_mode"`
		ReadOnly       bool   `json:"readonly"`
		Confirm        bool   `json:"confirm"`
		Audience       string `json:"audience"`
	}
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
	links, _ := h.deps.Content.ListDeckThreads(r.Context(), actor, targetThreadID, res.DeckID)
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
	var body struct {
		TargetThreadID *int64 `json:"target_thread_id"`
	}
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

func (h *Handler) handleSetDeckAttachmentAccessMode(w http.ResponseWriter, r *http.Request) {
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
	targetThreadID, err := httpx.ParsePositiveID(r.PathValue("target_thread_id"), "target_thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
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
	if accessMode == "" {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Field 'access_mode' is required.",
			"Provide access_mode ('edit' or 'read') or readonly (boolean).",
			apiv3.FieldProblem{Name: "access_mode", Problem: "must be 'edit' or 'read'"},
		))
		return
	}
	res, err := h.deps.Content.SetDeckAttachmentAccessMode(r.Context(), actor, threadID, docID, targetThreadID, accessMode)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.MessageID > 0 {
		h.deps.PublishThreadMessageWakeup(r.Context(), targetThreadID, res.MessageID, domain.MessageKindSystem)
	}
	httpx.WriteJSON(w, http.StatusOK, deckAccessModeResponse{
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
