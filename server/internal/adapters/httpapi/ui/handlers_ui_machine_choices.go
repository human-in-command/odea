package ui

import (
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// MachineChoiceItem is one persisted machine inventory decision.
type MachineChoiceItem struct {
	DecidedAt string             `json:"decided_at"`
	DecidedBy string             `json:"decided_by"`
	ID        int64              `json:"id"`
	Key       string             `json:"key"`
	Kind      domain.ChoiceKind  `json:"kind"`
	Machine   string             `json:"machine"`
	State     domain.ChoiceState `json:"state"`
}

// MachineChoicesResponse lists all persisted inventory decisions for the operator's machines.
type MachineChoicesResponse struct {
	Choices map[string]map[string]map[string]string `json:"choices"`
	Count   int                                     `json:"count"`
	Items   []MachineChoiceItem                     `json:"items"`
}

func (h *Handler) handleUIMachineChoices(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	rows, err := h.deps.UI.ListUIMachineChoices(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	choicesMap := make(map[string]map[string]map[string]string)
	items := make([]MachineChoiceItem, 0, len(rows))
	for _, row := range rows {
		kindStr := string(row.Kind)
		stateStr := string(row.State)
		if choicesMap[row.MachineName] == nil {
			choicesMap[row.MachineName] = make(map[string]map[string]string)
		}
		if choicesMap[row.MachineName][kindStr] == nil {
			choicesMap[row.MachineName][kindStr] = make(map[string]string)
		}
		choicesMap[row.MachineName][kindStr][row.Key] = stateStr
		items = append(items, MachineChoiceItem{
			DecidedAt: row.DecidedAt.UTC().Format(time.RFC3339Nano),
			DecidedBy: row.DecidedBy,
			ID:        row.ID,
			Key:       row.Key,
			Kind:      row.Kind,
			Machine:   row.MachineName,
			State:     row.State,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, MachineChoicesResponse{
		Choices: choicesMap,
		Count:   len(items),
		Items:   items,
	})
}
