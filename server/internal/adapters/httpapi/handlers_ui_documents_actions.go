package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	uihttp "odea/server/internal/adapters/httpapi/ui"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type uiDocumentIDsBody struct {
	IDs []int64 `json:"ids"`
}

type fileRemarkPrep struct {
	thread  domain.ThreadSummary
	deck    domain.Deck
	remarks []domain.BlockRemark
}

func parseUniqueDocumentIDs(r *http.Request) ([]int64, error) {
	var body uiDocumentIDsBody
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&body); err != nil {
		return nil, domain.InvalidInput(apiv3.CodeInvalidField, "Invalid JSON body.", "Provide {\"ids\": [1, 2, ...]}.")
	}
	if len(body.IDs) == 0 || len(body.IDs) > uihttp.DeckBatchIDsMax {
		return nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("ids must contain between 1 and %d positive integers.", uihttp.DeckBatchIDsMax),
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

func orderKnownDeckItems(wanted []int64, items []uihttp.DeckInboxItem) ([]uihttp.DeckInboxItem, []int64) {
	byID := make(map[int64]uihttp.DeckInboxItem, len(items))
	for _, it := range items {
		byID[it.DeckRowID()] = it
	}
	unknown := make([]int64, 0)
	orderedKnown := make([]uihttp.DeckInboxItem, 0, len(items))
	for _, id := range wanted {
		if it, ok := byID[id]; ok {
			orderedKnown = append(orderedKnown, it)
		} else {
			unknown = append(unknown, id)
		}
	}
	return orderedKnown, unknown
}

func hasEligibleOpenHumanDeck(orderedKnown []uihttp.DeckInboxItem) bool {
	for _, it := range orderedKnown {
		if it.DeckStateValue() != "filed" && it.DeckAudience() == "human" && it.DeckArchivedAt() == nil && it.DeckThreadState() == "open" {
			return true
		}
	}
	return false
}

func (rt *Router) loadFileRemarkPreps(
	ctx context.Context,
	actor domain.Actor,
	orderedKnown []uihttp.DeckInboxItem,
) (int64, string, map[int64]fileRemarkPrep, error) {
	remarkPreps := make(map[int64]fileRemarkPrep)
	if !hasEligibleOpenHumanDeck(orderedKnown) || rt.deps.Content == nil {
		return 0, "", remarkPreps, nil
	}
	humanAgentID, _, whoName, err := rt.lookupDeckActor(ctx, actor)
	if err != nil {
		return 0, "", remarkPreps, nil
	}
	humanIDs := contenthttp.LoadOperatorHumanAgentIDs(ctx, rt.deps.Content, actor.UserID, humanAgentID)
	for _, it := range orderedKnown {
		if it.DeckStateValue() == "filed" || it.DeckAudience() != "human" || it.DeckArchivedAt() != nil || it.DeckThreadState() != "open" {
			continue
		}
		remarks, rErr := contenthttp.LoadOpenHumanDeckRemarks(ctx, rt.deps.Content, it.DeckRowID(), it.DeckThreadID(), humanIDs, nil)
		if rErr != nil {
			return 0, "", nil, rErr
		}
		if len(remarks) == 0 {
			continue
		}
		th, thErr := rt.loadThreadForDeckAction(ctx, actor, it.DeckThreadID(), true)
		if thErr != nil {
			continue
		}
		deck, dErr := rt.deps.Content.GetDeck(ctx, actor, it.DeckThreadID(), it.DeckRowID(), false)
		if dErr != nil {
			continue
		}
		remarkPreps[it.DeckRowID()] = fileRemarkPrep{
			thread:  th,
			deck:    deck,
			remarks: remarks,
		}
	}
	return humanAgentID, whoName, remarkPreps, nil
}

func (rt *Router) prepareUIFileDocumentInputs(
	ctx context.Context,
	actor domain.Actor,
	orderedKnown []uihttp.DeckInboxItem,
) ([]contentapp.UIFileDocumentItem, error) {
	humanAgentID, whoName, remarkPreps, err := rt.loadFileRemarkPreps(ctx, actor, orderedKnown)
	if err != nil {
		return nil, err
	}
	out := make([]contentapp.UIFileDocumentItem, 0, len(orderedKnown))
	for _, it := range orderedKnown {
		notifyImmediate := it.DeckAudience() == "human" && it.DeckArchivedAt() == nil && it.DeckThreadState() == "open" && rt.deps.Content != nil
		item := contentapp.UIFileDocumentItem{
			DeckID:          it.DeckRowID(),
			ThreadID:        it.DeckThreadID(),
			AlreadyFiled:    it.DeckStateValue() == "filed",
			NotifyImmediate: notifyImmediate,
		}
		if !item.AlreadyFiled {
			if prep, ok := remarkPreps[it.DeckRowID()]; ok {
				item.RecordNotification = true
				content, eventData, emit := contenthttp.BuildDeckReviewExitMessage(prep.thread.ID, prep.deck, whoName, prep.remarks)
				if emit {
					_, rawEventData, err := domain.EncodeEventFields(eventData)
					if err != nil {
						return nil, fmt.Errorf("encode review exit event: %w", err)
					}
					item.SystemMessage = &contentapp.UIDeckSystemMessage{
						Thread:        prep.thread,
						CausedByAgent: humanAgentID,
						Content:       content,
						EventData:     rawEventData,
					}
				}
			} else if notifyImmediate {
				item.RecordNotification = true
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func (rt *Router) dispatchFiledDeckNotifications(
	ctx context.Context,
	actor domain.Actor,
	notifications []contentapp.UIFileDocumentNotification,
) []string {
	woken := make([]string, 0)
	for _, n := range notifications {
		if n.MsgID > 0 {
			rt.publishThreadMessageWakeup(ctx, n.ThreadID, n.MsgID, domain.MessageKindSystem)
			// Only a filed deck with actual feedback (a system message posted
			// in the thread) justifies waking a hibernated session: a silent
			// "read/filed" classification must let it sleep.
			rt.wakeHibernatedThread(ctx, n.ThreadID)
		}
		if rt.deps.Content != nil {
			if names, err := rt.deps.Content.WarnDeckEnd(ctx, actor, n.ThreadID, n.DeckID); err == nil {
				woken = append(woken, names...)
			}
		}
	}
	return woken
}

type fileDocumentsResponseJSON struct {
	Filed   []int64  `json:"filed"`
	Already []int64  `json:"already"`
	Unknown []int64  `json:"unknown"`
	At      string   `json:"at"`
	Woken   []string `json:"woken"`
}

type takeOutDocumentsResponseJSON struct {
	Done    []int64 `json:"done"`
	Already []int64 `json:"already"`
	Unknown []int64 `json:"unknown"`
	At      string  `json:"at"`
}

type visitDeckResponseJSON struct {
	DocumentID int64              `json:"document_id"`
	ThreadID   int64              `json:"thread_id"`
	SeenAt     string             `json:"seen_at"`
	OpenedAt   string             `json:"opened_at"`
	News       httpx.DeckNewsJSON `json:"news"`
}

func (rt *Router) handleUIFileDocuments(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	wanted, err := parseUniqueDocumentIDs(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.deps.DBReady || rt.deps.Content == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "None of these documents is visible.", "Use IDs returned by GET /api/v3/ui/documents."))
		return
	}

	now := rt.deps.Clock.Now().UTC()
	items, err := rt.loadDeckInboxItems(r.Context(), actor.UserID, now, nil, wanted)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if len(items) == 0 {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "None of these documents is in a thread you can see.", "Use IDs returned by GET /api/v3/ui/documents."))
		return
	}

	orderedKnown, unknown := orderKnownDeckItems(wanted, items)
	fileItems, err := rt.prepareUIFileDocumentInputs(r.Context(), actor, orderedKnown)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	res, err := rt.deps.Content.FileUIDocuments(r.Context(), contentapp.FileUIDocumentsInput{
		UserID: actor.UserID,
		Now:    now,
		Items:  fileItems,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}

	woken := rt.dispatchFiledDeckNotifications(r.Context(), actor, res.Notifications)
	httpx.WriteJSON(w, http.StatusOK, fileDocumentsResponseJSON{
		Filed:   res.Filed,
		Already: res.Already,
		Unknown: unknown,
		At:      now.Format(time.RFC3339Nano),
		Woken:   woken,
	})
}

func (rt *Router) handleUIUnfileDocuments(w http.ResponseWriter, r *http.Request) {
	rt.handleUITakeOutDocuments(w, r, false)
}

func (rt *Router) handleUINewDocuments(w http.ResponseWriter, r *http.Request) {
	rt.handleUITakeOutDocuments(w, r, true)
}

func (rt *Router) handleUITakeOutDocuments(w http.ResponseWriter, r *http.Request, resetToNew bool) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	wanted, err := parseUniqueDocumentIDs(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.deps.DBReady || rt.deps.Content == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "None of these documents is visible.", "Use IDs returned by GET /api/v3/ui/documents."))
		return
	}

	now := rt.deps.Clock.Now().UTC()
	items, err := rt.loadDeckInboxItems(r.Context(), actor.UserID, now, nil, wanted)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if len(items) == 0 {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "None of these documents is in a thread you can see.", "Use IDs returned by GET /api/v3/ui/documents."))
		return
	}

	orderedKnown, unknown := orderKnownDeckItems(wanted, items)
	takeOutItems := make([]contentapp.UITakeOutDocumentItem, 0, len(orderedKnown))
	for _, it := range orderedKnown {
		takeOutItems = append(takeOutItems, contentapp.UITakeOutDocumentItem{
			DeckID: it.DeckRowID(),
			State:  it.DeckStateValue(),
		})
	}
	res, err := rt.deps.Content.TakeOutUIDocuments(r.Context(), contentapp.TakeOutUIDocumentsInput{
		UserID:     actor.UserID,
		Now:        now,
		ResetToNew: resetToNew,
		Items:      takeOutItems,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, takeOutDocumentsResponseJSON{
		Done:    res.Done,
		Already: res.Already,
		Unknown: unknown,
		At:      now.Format(time.RFC3339Nano),
	})
}

func (rt *Router) handleUIVisitDeck(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	documentID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.deps.DBReady || rt.deps.Content == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Deck not found.", "Verify the thread and document IDs."))
		return
	}

	exists, err := rt.deps.Content.IsDeckVisibleInThread(r.Context(), actor.UserID, documentID, threadID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !exists {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Deck not found.", "Verify the thread and document IDs."))
		return
	}

	selfIDs, err := rt.loadHumanSelfAgentIDs(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	newsByDeck, err := rt.loadDeckNewsBulk(r.Context(), actor.UserID, []int64{documentID}, selfIDs)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	news := newsByDeck[documentID]

	now := rt.deps.Clock.Now().UTC()
	if _, err := rt.deps.Content.RecordUIDeckVisit(r.Context(), actor.UserID, documentID, news.HasAny(), now); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}

	nowISO := now.Format(time.RFC3339Nano)
	httpx.WriteJSON(w, http.StatusOK, visitDeckResponseJSON{
		DocumentID: documentID,
		ThreadID:   threadID,
		SeenAt:     nowISO,
		OpenedAt:   nowISO,
		News:       news.ToJSON(),
	})
}
