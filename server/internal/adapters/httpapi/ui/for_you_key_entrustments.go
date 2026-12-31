package ui

import (
	"time"

	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type ForYouKeyEntrustmentJSON struct {
	ID          int64                            `json:"id"`
	State       apiv3.CredentialEntrustmentState `json:"state"`
	Label       string                           `json:"label"`
	Provider    string                           `json:"provider"`
	Machine     string                           `json:"machine"`
	StopsTools  []string                         `json:"stops_tools"`
	Requester   string                           `json:"requester"`
	ThreadID    *int64                           `json:"thread_id"`
	RequestedAt time.Time                        `json:"requested_at"`
	ExpiresAt   time.Time                        `json:"expires_at"`
}

func forYouKeyEntrustmentsJSON(rows []uiports.UIForYouKeyEntrustmentRow) []ForYouKeyEntrustmentJSON {
	out := make([]ForYouKeyEntrustmentJSON, 0, len(rows))
	for _, row := range rows {
		out = append(out, ForYouKeyEntrustmentJSON{
			ID: row.RequestID, State: apiv3.CredentialEntrustmentState(row.RequestState), Label: row.Label,
			Provider: row.Provider, Machine: row.Machine, StopsTools: append([]string{}, row.StopsTools...),
			Requester: row.RequesterHandle, ThreadID: row.ThreadID, ExpiresAt: row.ExpiresAt.UTC(),
			RequestedAt: row.RequestedAt.UTC(),
		})
	}
	return out
}
