package ui

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type documentIDsBody struct {
	_   struct{} `api:"name=IdsBody"`
	IDs []int64  `json:"ids" api:"required,max=500,min=1"`
}

func parseUniqueDocumentIDs(writer http.ResponseWriter, r *http.Request) ([]int64, error) {
	var body documentIDsBody
	if err := httpx.DecodeJSON(writer, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		return nil, err
	}
	if len(body.IDs) == 0 || len(body.IDs) > DeckBatchIDsMax {
		return nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("ids must contain between 1 and %d positive integers.", DeckBatchIDsMax),
			"Provide a non-empty list of document IDs.",
		)
	}
	seen := make(map[int64]struct{}, len(body.IDs))
	unique := make([]int64, 0, len(body.IDs))
	for _, id := range body.IDs {
		if id <= 0 {
			return nil, domain.InvalidInput(apiv3.CodeInvalidField, "All document IDs must be positive integers.", "Use IDs returned by GET /api/v3/ui/documents.")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	return unique, nil
}

func orderKnownDeckItems(wanted []int64, items []DeckInboxItem) ([]DeckInboxItem, []int64) {
	byID := make(map[int64]DeckInboxItem, len(items))
	for _, it := range items {
		byID[it.DeckRowID()] = it
	}
	unknown := make([]int64, 0)
	orderedKnown := make([]DeckInboxItem, 0, len(items))
	for _, id := range wanted {
		if it, ok := byID[id]; ok {
			orderedKnown = append(orderedKnown, it)
		} else {
			unknown = append(unknown, id)
		}
	}
	return orderedKnown, unknown
}

func filingDecks(orderedKnown []DeckInboxItem) []FilingDeck {
	out := make([]FilingDeck, 0, len(orderedKnown))
	for _, it := range orderedKnown {
		out = append(out, FilingDeck{
			DeckID:       it.DeckRowID(),
			ThreadID:     it.DeckThreadID(),
			AlreadyFiled: it.filed(),
			Audience:     it.DeckAudience(),
			ThreadState:  it.DeckThreadState(),
			Archived:     it.DeckArchivedAt() != nil,
			State:        it.row.DeckState,
			Round:        it.row.Round,
		})
	}
	return out
}

func (h *Handler) filingHooks() FilingHooks {
	return FilingHooks{
		LookupActor: h.deps.LookupDeckActor,
		LoadThread:  h.deps.LoadThreadForDeckAction,
		PublishMessage: func(ctx context.Context, threadID, messageID int64) {
			h.PublishThreadMessageWakeup(ctx, threadID, messageID, domain.MessageKindSystem)
		},
		WakeHibernated:     h.WakeHibernatedThread,
		WakeHibernatedLine: h.WakeHibernatedLine,
	}
}

type fileDocumentsResponseJSON struct {
	Filed     []int64               `json:"filed"`
	Already   []int64               `json:"already"`
	Newer     []int64               `json:"newer,omitempty"`
	Unknown   []int64               `json:"unknown"`
	At        string                `json:"at"`
	Woken     []string              `json:"woken"`
	Documents []writtenDocumentJSON `json:"documents,omitempty"`
}

type takeOutDocumentsResponseJSON struct {
	Done      []int64               `json:"done"`
	Already   []int64               `json:"already"`
	Unknown   []int64               `json:"unknown"`
	At        string                `json:"at"`
	Documents []writtenDocumentJSON `json:"documents,omitempty"`
}

type visitDeckResponseJSON struct {
	DocumentID int64                `json:"document_id"`
	ThreadID   int64                `json:"thread_id"`
	SeenAt     string               `json:"seen_at"`
	OpenedAt   string               `json:"opened_at"`
	News       httpx.DeckNewsJSON   `json:"news"`
	Document   *writtenDocumentJSON `json:"document,omitempty"`
}

func (h *Handler) loadFileableDeckItems(ctx context.Context, userID int64, now time.Time, wanted []int64) ([]DeckInboxItem, error) {
	items, err := h.LoadDeckInboxItems(ctx, userID, now, nil, wanted, domain.DeckInboxScopeAll)
	return slices.DeleteFunc(items, DeckInboxItem.inPreparation), err
}

// HandleUIFileDocuments files one or more decks for the signed-in operator.
func (h *Handler) HandleUIFileDocuments(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	wanted, err := parseUniqueDocumentIDs(w, r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.deps.DBReady || h.deps.ContentActions == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "None of these documents is visible.", "Use IDs returned by GET /api/v3/ui/documents."))
		return
	}

	now := h.deps.Clock.Now().UTC()
	items, err := h.loadFileableDeckItems(r.Context(), actor.UserID, now, wanted)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if len(items) == 0 {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "None of these documents is in a thread you can see.", "Use IDs returned by GET /api/v3/ui/documents."))
		return
	}

	named, err := versionFiled(r, wanted)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	orderedKnown, unknown := orderKnownDeckItems(wanted, items)
	res, err := h.deps.ContentActions.FileDocuments(r.Context(), FilingRequest{
		Actor: actor,
		Now:   now,
		Decks: filingDecks(orderedKnown),
		Named: named,
		Hooks: h.filingHooks(),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, fileDocumentsResponseJSON{
		Documents: h.writtenDocuments(r.Context(), actor.UserID, wanted),
		Filed:     res.Filed,
		Already:   res.Already,
		Newer:     res.Newer,
		Unknown:   unknown,
		At:        now.Format(time.RFC3339Nano),
		Woken:     res.Woken,
	})
}

func (h *Handler) handleUIUnfileDocuments(w http.ResponseWriter, r *http.Request) {
	h.handleUITakeOutDocuments(w, r, false)
}

func (h *Handler) handleUINewDocuments(w http.ResponseWriter, r *http.Request) {
	h.handleUITakeOutDocuments(w, r, true)
}

func (h *Handler) handleUITakeOutDocuments(w http.ResponseWriter, r *http.Request, resetToNew bool) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	wanted, err := parseUniqueDocumentIDs(w, r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.deps.DBReady || h.deps.ContentActions == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "None of these documents is visible.", "Use IDs returned by GET /api/v3/ui/documents."))
		return
	}

	now := h.deps.Clock.Now().UTC()
	items, err := h.loadFileableDeckItems(r.Context(), actor.UserID, now, wanted)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if len(items) == 0 {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "None of these documents is in a thread you can see.", "Use IDs returned by GET /api/v3/ui/documents."))
		return
	}

	orderedKnown, unknown := orderKnownDeckItems(wanted, items)
	takeOutItems := make([]TakeOutDocumentItem, 0, len(orderedKnown))
	for _, it := range orderedKnown {
		takeOutItems = append(takeOutItems, TakeOutDocumentItem{
			DeckID: it.DeckRowID(),
			State:  string(it.reader.Inbox),
		})
	}
	res, err := h.deps.ContentActions.TakeOutUIDocuments(r.Context(), actor.UserID, now, resetToNew, takeOutItems)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, takeOutDocumentsResponseJSON{
		Documents: h.writtenDocuments(r.Context(), actor.UserID, wanted),
		Done:      res.Done,
		Already:   res.Already,
		Unknown:   unknown,
		At:        now.Format(time.RFC3339Nano),
	})
}

func (h *Handler) handleUIVisitDeck(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	documentID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.deps.DBReady || h.deps.ContentActions == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Deck not found.", "Verify the thread and document IDs."))
		return
	}

	exists, err := h.deps.ContentActions.IsDeckVisibleInThread(r.Context(), actor.UserID, documentID, threadID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !exists {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Deck not found.", "Verify the thread and document IDs."))
		return
	}

	selfIDs, err := h.LoadHumanSelfAgentIDs(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	newsByDeck, err := h.LoadDeckNewsBulk(r.Context(), actor.UserID, []int64{documentID}, selfIDs)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	news := newsByDeck[documentID]

	var round *int
	if r.URL.Query().Has("round") {
		n, err := httpx.ParsePositiveInt(r.URL.Query().Get("round"), "round")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		round = &n
	}
	now := h.deps.Clock.Now().UTC()
	before, err := h.LoadDeckInboxItems(r.Context(), actor.UserID, now, nil, []int64{documentID}, domain.DeckInboxScopeAll)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	// News brings a filed deck back only when its state says so: a deck that asks stays filed.
	broughtBack := news.HasAny() && (len(before) == 0 || !before[0].filed())
	if _, err := h.deps.ContentActions.RecordUIDeckVisit(r.Context(), actor.UserID, documentID, broughtBack, round, now); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	nowISO := now.Format(time.RFC3339Nano)
	var document *writtenDocumentJSON
	if after := h.writtenDocuments(r.Context(), actor.UserID, []int64{documentID}); len(after) == 1 {
		document = &after[0]
	}
	httpx.WriteJSON(w, http.StatusOK, visitDeckResponseJSON{
		Document:   document,
		DocumentID: documentID,
		ThreadID:   threadID,
		SeenAt:     nowISO,
		OpenedAt:   nowISO,
		News:       news.ToJSON(),
	})
}

func versionFiled(r *http.Request, wanted []int64) (*int, error) {
	if len(wanted) != 1 || !r.URL.Query().Has("round") {
		return nil, nil
	}
	n, err := httpx.ParsePositiveInt(r.URL.Query().Get("round"), "round")
	if err != nil {
		return nil, err
	}
	return &n, nil
}
