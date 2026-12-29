package ui

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestBuildAdminThreadClosePendingJSON(t *testing.T) {
	createdAt := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	payload := buildAdminThreadClosePendingJSON([]domain.PendingRequest{
		{
			RequestID:  42,
			Recipients: []string{"worker@box#s1", "alice@odea"},
			RecipientDetails: []domain.PendingRequestRecipient{
				{
					Handle:      "worker@box#s1",
					DisplayName: "Implementer",
					Role:        "Implementer",
					State:       apiv3.PendingRequestRecipientStateInProgress,
				},
				{
					Handle:      "alice@odea",
					DisplayName: "Alice",
					State:       apiv3.PendingRequestRecipientStatePending,
				},
			},
			Excerpt:   "Please review the schema",
			CreatedAt: createdAt,
		},
	})

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	var got adminThreadClosePendingJSON
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if got.Error != string(apiv3.CodePendingRequests) || len(got.Pending) != 1 {
		t.Fatalf("unexpected payload: %+v", got)
	}
	item := got.Pending[0]
	if item.RequestID != 42 || len(item.Recipients) != 2 || item.Recipients[0] != "worker@box#s1" || item.Recipients[1] != "alice@odea" {
		t.Fatalf("legacy fields altered: %+v", item)
	}
	if item.Excerpt != "Please review the schema" || item.CreatedAt != createdAt.Format(time.RFC3339Nano) {
		t.Fatalf("unexpected excerpt/created_at: %+v", item)
	}
	if len(item.RecipientDetails) != 2 ||
		item.RecipientDetails[0].State != apiv3.PendingRequestRecipientStateInProgress ||
		item.RecipientDetails[0].DisplayName != "Implementer" ||
		item.RecipientDetails[0].Role != "Implementer" ||
		item.RecipientDetails[1].State != apiv3.PendingRequestRecipientStatePending ||
		item.RecipientDetails[1].DisplayName != "Alice" {
		t.Fatalf("unexpected recipient_details: %+v", item.RecipientDetails)
	}
}
