package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// machineChoiceItem is one persisted machine inventory decision.
type machineChoiceItem struct {
	DecidedAt string             `json:"decided_at"`
	DecidedBy string             `json:"decided_by"`
	ID        int64              `json:"id"`
	Key       string             `json:"key"`
	Kind      domain.ChoiceKind  `json:"kind"`
	Machine   string             `json:"machine"`
	State     domain.ChoiceState `json:"state"`
}

// machineChoicesResponse lists all persisted inventory decisions for the operator's machines.
type machineChoicesResponse struct {
	Choices map[string]map[string]map[string]string `json:"choices"`
	Count   int                                     `json:"count"`
	Items   []machineChoiceItem                     `json:"items"`
}

func (rt *Router) handleUIMachineChoices(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if rt.deps.UI == nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	rows, err := rt.deps.UI.ListUIMachineChoices(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	choicesMap := make(map[string]map[string]map[string]string)
	items := make([]machineChoiceItem, 0, len(rows))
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
		items = append(items, machineChoiceItem{
			DecidedAt: row.DecidedAt.UTC().Format(time.RFC3339Nano),
			DecidedBy: row.DecidedBy,
			ID:        row.ID,
			Key:       row.Key,
			Kind:      row.Kind,
			Machine:   row.MachineName,
			State:     row.State,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, machineChoicesResponse{
		Choices: choicesMap,
		Count:   len(items),
		Items:   items,
	})
}
