package httpapi

import (
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestAbsentCapabilityEntryCarriesCodeOrFreeText(t *testing.T) {
	t.Parallel()
	byServer := httpx.CodedAbsentCapabilityEntry(apiv3.CapabilityUnavailable, "session", domain.NoticeSessionEnded)
	if byServer.Reason != nil || byServer.ReasonCode == nil || *byServer.ReasonCode != "session_ended" {
		t.Fatalf("server decision: %+v, want the code alone", byServer)
	}
	toolDecision := httpx.AbsentCapabilityEntry(string(apiv3.CapabilityUnavailable), "tool_excluded", "installation")
	if toolDecision.Reason != nil || toolDecision.ReasonCode == nil || *toolDecision.ReasonCode != "tool_excluded" {
		t.Fatalf("tool decision: %+v, want the code alone", toolDecision)
	}
	free := httpx.AbsentCapabilityEntry(string(apiv3.CapabilityUnsupported), "adapter x does not implement y()", "session")
	if free.Reason == nil || *free.Reason != "adapter x does not implement y()" || free.ReasonCode != nil {
		t.Fatalf("connector text: %+v, want the text alone", free)
	}
	yes := httpx.PresentCapabilityEntry("session")
	if yes.Reason != nil || yes.ReasonCode != nil {
		t.Fatalf("present entry: %+v, want null reason and null reason_code", yes)
	}
}
