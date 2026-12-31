package ui

import (
	"net/http"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestRefusedTerminationKeepsCodeAndReason(t *testing.T) {
	got := refusedTermination(7, domain.Conflict(apiv3.CodeSessionNotHibernated, "It woke up.", "Check it."))
	want := TerminateBatchResult{
		SessionID: 7,
		Status:    http.StatusConflict,
		Code:      string(apiv3.CodeSessionNotHibernated),
		Reason:    "It woke up.",
	}
	if got != want {
		t.Fatalf("refusedTermination = %+v, want %+v", got, want)
	}
}
