package content

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleDepositDocument(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Title    string `json:"title"`
		Content  string `json:"content"`
		Audience string `json:"audience"`
		Display  string `json:"display"`
		Pinned   bool   `json:"pinned"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	doc, err := h.deps.Content.DepositDocument(r.Context(), actor, threadID, contentapp.DepositDocumentInput{
		Title:    body.Title,
		Content:  body.Content,
		Audience: body.Audience,
		Display:  body.Display,
		Pinned:   body.Pinned,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.deps.PublishThreadMessageWakeup(r.Context(), threadID, 0, domain.MessageKindSystem)
	httpx.WriteJSON(w, http.StatusCreated, DocumentToJSON(doc, true))
}

func (h *Handler) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	includeArchived := httpx.QueryBool(r, "archived")
	limit := httpx.QueryInt(r, "limit", apiv3.PageLimitDefault)
	docs, err := h.deps.Content.ListDocuments(r.Context(), actor, threadID, includeArchived, limit)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("order")), "recent") {
		for i, j := 0, len(docs)-1; i < j; i, j = i+1, j-1 {
			docs[i], docs[j] = docs[j], docs[i]
		}
	}
	humanName := h.deps.LookupHumanDisplayName(r.Context(), actor.UserID)
	deckIDs := make([]int64, 0, len(docs))
	for _, d := range docs {
		if d.DeckID != nil && *d.DeckID > 0 {
			deckIDs = append(deckIDs, *d.DeckID)
		}
	}
	previewsByDeck, err := LoadDeckPreviewsBulk(r.Context(), h.deps.Content, deckIDs)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.maskDocumentsForViewer(r.Context(), actor.UserID, docs)
	items := make([]documentListItemResponse, 0, len(docs))
	for _, d := range docs {
		item := documentListItemResponse{
			DocumentResponse: DocumentToJSON(d, false),
			AudienceHuman:    httpx.OptionalString(humanName),
			HumanState:       documentHumanStateJSON(humanName),
		}
		var preview DeckPreview
		if d.DeckID != nil && *d.DeckID > 0 {
			preview = previewsByDeck[*d.DeckID]
		}
		if preview.Excerpt == "" && strings.TrimSpace(d.Content) != "" {
			preview.Excerpt = BuildDeckExcerpt(d.Content)
			preview.HasText = true
		}
		applyDocumentPreview(&item, preview)
		items = append(items, item)
	}
	httpx.WriteJSON(w, http.StatusOK, documentListResponse{
		Items:      items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
	})
}

func (h *Handler) handleGetDocument(w http.ResponseWriter, r *http.Request) {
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
	doc, err := h.deps.Content.GetDocument(r.Context(), actor, threadID, docID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.maskDocumentForViewer(r.Context(), actor.UserID, &doc)
	humanName := h.deps.LookupHumanDisplayName(r.Context(), actor.UserID)
	out := documentDetailResponse{
		DocumentResponse: DocumentToJSON(doc, true),
		HumanState:       documentHumanStateJSON(humanName),
	}
	if refs := h.reads().ResolveTextRefs(r.Context(), actor, doc.Content); refs != nil {
		out.Refs = refs
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) handleReplaceDocumentVersion(w http.ResponseWriter, r *http.Request) {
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
		Title   *string `json:"title"`
		Content string  `json:"content"`
		Pinned  *bool   `json:"pinned"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Content.ReplaceDocumentVersion(r.Context(), actor, threadID, docID, contentapp.ReplaceDocumentInput{
		Title:   body.Title,
		Content: body.Content,
		Pinned:  body.Pinned,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !res.Unchanged {
		var msgID int64
		if res.MessageID != nil {
			msgID = *res.MessageID
		}
		h.deps.PublishThreadMessageWakeup(r.Context(), threadID, msgID, domain.MessageKindSystem)
	}
	payload := documentReplaceResponse{
		DocumentResponse: DocumentToJSON(res.Document, true),
		Unchanged:        res.Unchanged,
	}
	if res.MessageID != nil {
		payload.Line = &documentMessageLine{ID: *res.MessageID}
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}
