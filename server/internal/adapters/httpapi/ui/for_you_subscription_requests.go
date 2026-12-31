package ui

import (
	"time"

	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type ForYouSubscriptionRequestJSON struct {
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

	Setting     apiv3.SubscriptionSetting `json:"setting"`
	ValueBefore string                    `json:"value_before"`
	Value       string                    `json:"value"`
	Why         string                    `json:"why"`
	Paid        bool                      `json:"paid"`
}

func forYouSubscriptionRequestsJSON(rows []uiports.UIForYouSubscriptionRequestRow) []ForYouSubscriptionRequestJSON {
	out := make([]ForYouSubscriptionRequestJSON, 0, len(rows))
	for _, row := range rows {
		out = append(out, ForYouSubscriptionRequestJSON{
			ID: row.RequestID, State: apiv3.CredentialEntrustmentState(row.RequestState), Label: row.Label,
			Provider: row.Provider, Machine: row.Machine, StopsTools: append([]string{}, row.StopsTools...),
			Requester: row.RequesterHandle, ThreadID: row.ThreadID, ExpiresAt: row.ExpiresAt.UTC(),
			Setting: apiv3.SubscriptionSetting(row.Setting), ValueBefore: row.ValueBefore, Value: row.Value,
			Why: row.Why, Paid: row.Paid,
			RequestedAt: row.RequestedAt.UTC(),
		})
	}
	return out
}
