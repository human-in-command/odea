package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type documentIDsBody struct {
	_   struct{} `api:"name=IdsBody"`
	IDs []int64  `json:"ids" api:"required,max=500,min=1"`
}

type fileRemarkPrep struct {
	thread  domain.ThreadSummary
	deck    domain.Deck
	remarks []domain.BlockRemark
	silent  bool // nothing to tell: no message and no line to the authors
	unsaid  bool
}

func parseUniqueDocumentIDs(r *http.Request) ([]int64, error) {
	var body documentIDsBody
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&body); err != nil {
		return nil, domain.InvalidInput(apiv3.CodeInvalidField, "Invalid JSON body.", "Provide {\"ids\": [1, 2, ...]}.")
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

func hasEligibleOpenHumanDeck(orderedKnown []DeckInboxItem) bool {
	for _, it := range orderedKnown {
		if !it.filed() && it.DeckAudience() == "human" && it.DeckArchivedAt() == nil && it.DeckThreadState() == "open" {
			return true
		}
	}
	return false
}

func (h *Handler) loadFileRemarkPreps(
	ctx context.Context,
	actor domain.Actor,
	orderedKnown []DeckInboxItem,
	named *int,
) (int64, string, map[int64]fileRemarkPrep, error) {
	remarkPreps := make(map[int64]fileRemarkPrep)
	if !hasEligibleOpenHumanDeck(orderedKnown) || h.deps.ContentActions == nil || h.deps.LookupDeckActor == nil || h.deps.LoadThreadForDeckAction == nil {
		return 0, "", remarkPreps, nil
	}
	humanAgentID, _, whoName, err := h.deps.LookupDeckActor(ctx, actor)
	if err != nil {
		return 0, "", remarkPreps, nil
	}
	humanIDs := h.deps.ContentActions.LoadOperatorHumanAgentIDs(ctx, actor.UserID, humanAgentID)
	for _, it := range orderedKnown {
		if it.filed() || it.DeckAudience() != "human" || it.DeckArchivedAt() != nil || it.DeckThreadState() != "open" {
			continue
		}
		th, thErr := h.deps.LoadThreadForDeckAction(ctx, actor, it.DeckThreadID(), true)
		if thErr != nil {
			continue
		}
		deck, dErr := h.deps.ContentActions.GetDeck(ctx, actor, it.DeckThreadID(), it.DeckRowID(), false)
		if dErr != nil {
			continue
		}
		deck, dErr = h.deps.ContentActions.DeckOnScreen(ctx, actor, it.DeckThreadID(), deck, named)
		if dErr != nil {
			return 0, "", nil, dErr
		}
		remarks, tells, rErr := h.deps.ContentActions.DeckExit(ctx, actor, deck, it.DeckThreadID(), humanIDs)
		if rErr != nil {
			return 0, "", nil, rErr
		}
		remarkPreps[it.DeckRowID()] = fileRemarkPrep{
			thread:  th,
			deck:    deck,
			remarks: remarks,
			silent:  !tells,
			unsaid:  tells && len(remarks) == 0 && (deck.Earlier == nil || len(deck.Earlier.Choices) == 0),
		}
	}
	return humanAgentID, whoName, remarkPreps, nil
}

func (h *Handler) prepareUIFileDocumentInputs(
	ctx context.Context,
	actor domain.Actor,
	orderedKnown []DeckInboxItem,
	named *int,
) ([]FileDocumentItem, map[int64]domain.Deck, error) {
	humanAgentID, whoName, remarkPreps, err := h.loadFileRemarkPreps(ctx, actor, orderedKnown, named)
	if err != nil {
		return nil, nil, err
	}
	out := make([]FileDocumentItem, 0, len(orderedKnown))
	for _, it := range orderedKnown {
		notifyImmediate := it.DeckAudience() == "human" && it.DeckArchivedAt() == nil && it.DeckThreadState() == "open" && h.deps.ContentActions != nil
		item := FileDocumentItem{
			DeckID:          it.DeckRowID(),
			ThreadID:        it.DeckThreadID(),
			AlreadyFiled:    it.filed(),
			NotifyImmediate: notifyImmediate,
			Version:         domain.ReaderRound(it.row.DeckState, it.row.Round, named),
		}
		if !item.AlreadyFiled {
			if prep, ok := remarkPreps[it.DeckRowID()]; ok && !prep.silent && !prep.unsaid {
				item.RecordNotification = true
				content, eventData, emit := h.deps.ContentActions.BuildDeckReviewExitMessage(prep.thread.ID, prep.deck, whoName, prep.remarks)
				if emit {
					_, rawEventData, err := domain.EncodeEventFields(eventData)
					if err != nil {
						return nil, nil, fmt.Errorf("encode review exit event: %w", err)
					}
					item.SystemMessage = &FileDeckSystemMessage{
						Thread:        prep.thread,
						CausedByAgent: humanAgentID,
						Content:       content,
						EventData:     rawEventData,
						EarlierOnly:   eventData.EarlierOnly,
					}
				}
			} else if notifyImmediate && !prep.silent {
				item.RecordNotification = true
			}
		}
		out = append(out, item)
	}
	filed := make(map[int64]domain.Deck, len(remarkPreps))
	for id, prep := range remarkPreps {
		filed[id] = prep.deck
	}
	return out, filed, nil
}

func (h *Handler) dispatchFiledDeckNotifications(
	ctx context.Context,
	actor domain.Actor,
	notifications []FileDocumentNotification,
	filed map[int64]domain.Deck,
) []string {
	woken := make([]string, 0)
	for _, n := range notifications {
		if n.MsgID > 0 {
			h.PublishThreadMessageWakeup(ctx, n.ThreadID, n.MsgID, domain.MessageKindSystem)
			// Only a filed deck with actual feedback (a system message posted
			// in the thread) justifies waking a hibernated session: a silent
			// "read/filed" classification must let it sleep.
			h.WakeHibernatedThread(ctx, n.ThreadID)
		}
		if h.deps.ContentActions != nil {
			if names, err := h.deps.ContentActions.WarnDeckEnd(ctx, actor, n.ThreadID, n.DeckID, filedDeck(filed, n.DeckID)); err == nil {
				woken = append(woken, names...)
			}
		}
	}
	return woken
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

// HandleUIFileDocuments files one or more decks for the signed-in operator.
func (h *Handler) HandleUIFileDocuments(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	wanted, err := parseUniqueDocumentIDs(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.deps.DBReady || h.deps.ContentActions == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "None of these documents is visible.", "Use IDs returned by GET /api/v3/ui/documents."))
		return
	}

	now := h.deps.Clock.Now().UTC()
	items, err := h.LoadDeckInboxItems(r.Context(), actor.UserID, now, nil, wanted, domain.DeckInboxScopeAll)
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
	fileItems, filed, err := h.prepareUIFileDocumentInputs(r.Context(), actor, orderedKnown, named)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.ContentActions.FileUIDocuments(r.Context(), actor.UserID, now, fileItems)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	woken := h.dispatchFiledDeckNotifications(r.Context(), actor, res.Notifications, filed)
	httpx.WriteJSON(w, http.StatusOK, fileDocumentsResponseJSON{
		Documents: h.writtenDocuments(r.Context(), actor.UserID, wanted),
		Filed:     res.Filed,
		Already:   res.Already,
		Newer:     res.Newer,
		Unknown:   unknown,
		At:        now.Format(time.RFC3339Nano),
		Woken:     woken,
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
	wanted, err := parseUniqueDocumentIDs(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.deps.DBReady || h.deps.ContentActions == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "None of these documents is visible.", "Use IDs returned by GET /api/v3/ui/documents."))
		return
	}

	now := h.deps.Clock.Now().UTC()
	items, err := h.LoadDeckInboxItems(r.Context(), actor.UserID, now, nil, wanted, domain.DeckInboxScopeAll)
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

func filedDeck(filed map[int64]domain.Deck, id int64) *domain.Deck {
	if d, ok := filed[id]; ok {
		return &d
	}
	return nil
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
