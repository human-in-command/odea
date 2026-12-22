package machines

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// AdminMachineTokenJSON describes the active token of a machine in admin inventory.
type AdminMachineTokenJSON struct {
	IssuedAt   string  `json:"issued_at"`
	IssuedVia  string  `json:"issued_via"`
	LastUsedAt *string `json:"last_used_at"`
	UsesCount  int64   `json:"uses_count"`
	LastIP     *string `json:"last_ip"`
}

// AdminMachineIdentityJSON describes a non-human agent of a machine in admin inventory.
type AdminMachineIdentityJSON struct {
	Name              string  `json:"name"`
	AgentType         string  `json:"agent_type"`
	Repo              string  `json:"repo"`
	SessionsOpen      int     `json:"sessions_open"`
	SessionsListening int     `json:"sessions_listening"`
	LastSeenAt        *string `json:"last_seen_at"`
}

// ListAdminMachinesResponseJSON is the response payload for GET /api/v3/admin/machines.
type ListAdminMachinesResponseJSON struct {
	Items      []MachineRecordJSON `json:"items"`
	Machines   []MachineRecordJSON `json:"machines"`
	Total      int                 `json:"total"`
	HasMore    bool                `json:"has_more"`
	NextCursor *string             `json:"next_cursor"`
	Unread     []apiv3.UnreadPart  `json:"unread,omitempty"`
}

// ListUIMachinesResponseJSON is the response payload for GET /api/v3/ui/machines.
type ListUIMachinesResponseJSON struct {
	Machines []MachineRecordJSON `json:"machines"`
	Items    []MachineRecordJSON `json:"items"`
}

func (h *Handler) handleListAdminMachines(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	includeRetired := r.URL.Query().Get("retired") == "true" || r.URL.Query().Get("retired") == "1"
	// kind narrows the rows: "machine" leaves out the internal entries (the web
	// interface, the guest gateway), which no connector runs on.
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != "machine" && kind != "application" {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Machine kind must be 'machine' or 'application'.",
			"Use kind=machine or kind=application, or leave it out.",
			apiv3.FieldProblem{Name: "kind", Problem: "must be machine or application"},
		))
		return
	}
	list, err := h.deps.Machines.ListAdminMachines(r.Context(), actor, includeRetired)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	machineIDs := make([]int64, 0, len(list))
	for _, m := range list {
		machineIDs = append(machineIDs, m.ID)
	}

	activeTokens := make(map[int64]*AdminMachineTokenJSON)
	mergedInto := make(map[int64]string)
	identitiesByMachine := make(map[int64][]AdminMachineIdentityJSON)
	var unread []apiv3.UnreadPart
	if h.deps.Machines != nil && len(machineIDs) > 0 {
		details := h.deps.Machines.GetAdminMachineDetails(r.Context(), machineIDs, h.deps.Clock.Now().UTC().Add(-90*time.Second))
		unread = details.Unread
		for _, t := range details.Tokens {
			activeTokens[t.MachineID] = &AdminMachineTokenJSON{
				IssuedAt:   t.IssuedAt.UTC().Format(time.RFC3339Nano),
				IssuedVia:  t.IssuedVia,
				LastUsedAt: httpx.NullableTimeStr(t.LastUsedAt),
				UsesCount:  t.UsesCount,
				LastIP:     t.LastIP,
			}
		}
		for id, name := range details.MergedInto {
			mergedInto[id] = name
		}
		for _, id := range details.Identities {
			identitiesByMachine[id.MachineID] = append(identitiesByMachine[id.MachineID], AdminMachineIdentityJSON{
				Name:              id.Name,
				AgentType:         id.AgentType,
				Repo:              id.Repo,
				SessionsOpen:      id.SessionsOpen,
				SessionsListening: id.SessionsListening,
				LastSeenAt:        httpx.NullableTimeStr(id.LastSeenAt),
			})
		}
	}

	items := assembleAdminMachines(list, activeTokens, mergedInto, identitiesByMachine, kind, actor.UserID)
	httpx.WriteJSON(w, http.StatusOK, ListAdminMachinesResponseJSON{
		Items:      items,
		Machines:   items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
		Unread:     unread,
	})
}

func (h *Handler) handleListUIMachines(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	includeRetired := r.URL.Query().Get("retired") == "true" || r.URL.Query().Get("retired") == "1"
	list, err := h.deps.Machines.ListMachines(r.Context(), actor, includeRetired)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]MachineRecordJSON, 0, len(list))
	for _, m := range list {
		items = append(items, MachineToJSON(m))
	}
	httpx.WriteJSON(w, http.StatusOK, ListUIMachinesResponseJSON{Machines: items, Items: items})
}

func assembleAdminMachines(list []domain.Machine, activeTokens map[int64]*AdminMachineTokenJSON, mergedInto map[int64]string, identitiesByMachine map[int64][]AdminMachineIdentityJSON, kind string, viewerUserID int64) []MachineRecordJSON {
	items := make([]MachineRecordJSON, 0, len(list))
	for _, m := range list {
		var tok *AdminMachineTokenJSON
		if t, ok := activeTokens[m.ID]; ok {
			tok = t
		}
		if m.IsOperator {
			continue // not a machine
		}
		if kind != "" && m.Kind != kind {
			continue
		}
		obj := MachineToJSON(m)
		obj.ActiveToken = tok
		// `mine`: the caller owns the machine.
		mine := m.OwnerUserID == viewerUserID
		obj.Mine = &mine
		if idents := identitiesByMachine[m.ID]; idents != nil {
			obj.Identities = idents
		}
		if target, ok := mergedInto[m.ID]; ok && target != "" {
			obj.MergedInto = &target
		}
		items = append(items, obj)
	}
	return items
}
