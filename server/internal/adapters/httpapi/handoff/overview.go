package handoff

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type listUIHandoffsResponseJSON struct {
	Handoffs []HandoffJSON `json:"handoffs"`
	Items    []HandoffJSON `json:"items"`
}

func (h *handler) handleListUIHandoffs(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	q := r.URL.Query()
	includeSeen := q.Get("all") == "true" || q.Get("all") == "1" || q.Get("include_seen") == "true"
	limit, err := httpx.ParseOptionalInt(q.Get("limit"), "limit")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	list, err := h.deps.Handoffs.ListUIHandoffs(r.Context(), actor, includeSeen, limit)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	statuses, _ := h.deps.Handoffs.ListHandoffReturnStatuses(r.Context(), list, 0) // best effort: the list is served without the return statuses
	items := make([]HandoffJSON, 0, len(list))
	for _, item := range list {
		items = append(items, HandoffToJSON(item, statuses[item.ID]))
	}
	httpx.WriteJSON(w, http.StatusOK, listUIHandoffsResponseJSON{Handoffs: items, Items: items})
}

type markHandoffSeenResponseJSON struct {
	Handoff HandoffJSON `json:"handoff"`
	Seen    bool        `json:"seen"`
}

func (h *handler) handleMarkHandoffSeen(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	handoffID, err := httpx.ParsePositiveID(r.PathValue("handoff_id"), "handoff_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	handoff, err := h.deps.Handoffs.MarkHandoffSeen(r.Context(), actor, handoffID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var retStatus *domain.HandoffReturnStatus
	if handoff.State == domain.HandoffStateDone {
		if st, err := h.deps.Handoffs.GetHandoffReturnStatus(r.Context(), handoff.ID, 0); err == nil { // best effort: the handoff is marked seen, without its return status
			retStatus = st
		}
	}
	httpx.WriteJSON(w, http.StatusOK, markHandoffSeenResponseJSON{
		Handoff: HandoffToJSON(handoff, retStatus),
		Seen:    true,
	})
}
