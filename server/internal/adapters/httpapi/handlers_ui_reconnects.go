package httpapi

import (
	"net/http"
	"time"
)

// uiReconnectItem is one reconnect stream in GET /api/v3/ui/reconnects.
// machine_id is null when not tied to a machine; message, url and user_code are
// "" when unset.
type uiReconnectItem struct {
	AwaitingCode bool   `json:"awaiting_code"`
	CreatedAt    string `json:"created_at"`
	ExpiresAt    string `json:"expires_at"`
	ID           string `json:"id"`
	MachineID    *int64 `json:"machine_id"`
	Message      string `json:"message"`
	Step         string `json:"step"`
	Tool         string `json:"tool"`
	URL          string `json:"url"`
	UserCode     string `json:"user_code"`
}

// uiReconnectsResponse is GET /api/v3/ui/reconnects. items is always [] (never
// null).
type uiReconnectsResponse struct {
	Count int               `json:"count"`
	Items []uiReconnectItem `json:"items"`
}

func (rt *Router) handleUIReconnects(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if err := rt.ensureReconnectTable(r.Context()); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	rows, err := rt.deps.UI.ListUIReconnects(r.Context(), actor)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	items := make([]uiReconnectItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, uiReconnectItem{
			ID:           row.ID,
			MachineID:    row.MachineID,
			Tool:         row.Tool,
			Step:         row.Step,
			URL:          derefStrPtr(row.URL),
			UserCode:     derefStrPtr(row.UserCode),
			AwaitingCode: row.AwaitingCode,
			Message:      derefStrPtr(row.Message),
			CreatedAt:    row.CreatedAt.UTC().Format(time.RFC3339Nano),
			ExpiresAt:    row.ExpiresAt.UTC().Format(time.RFC3339Nano),
		})
	}
	WriteJSON(w, http.StatusOK, uiReconnectsResponse{
		Items: items,
		Count: len(items),
	})
}
