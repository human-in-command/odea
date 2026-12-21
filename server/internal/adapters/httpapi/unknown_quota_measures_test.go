package httpapi

import (
	"testing"
	"time"

	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

func TestQuotaUsageSummaryKeepsUnknownApartFromZero(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	// Quota account usage summary propagates measure states.
	qEntry := &uiQuotaAccountItem{}
	enrichQuotaAccountEntry(qEntry, 1, "google", nil, sessionports.OwnerAccountUsageSummary{
		ByAccount: map[int64]sessionports.AccountUsageSummary{
			1: {
				Last24h: sessionports.AccountUsageBucket{Tokens: 500, CacheWriteReported: false, RequestsReported: false},
				Last7d:  sessionports.AccountUsageBucket{Tokens: 500, CacheWriteReported: true, RequestsReported: true},
			},
		},
	}, now)
	if qEntry.Usage24h.CacheWriteMeasure != apiv3.MeasureNotReported || qEntry.Usage24h.RequestsMeasure != apiv3.MeasureNotReported {
		t.Fatalf("expected 24h not_reported, got %+v", qEntry.Usage24h)
	}
	if qEntry.Usage7d.CacheWriteMeasure != apiv3.MeasureMeasured || qEntry.Usage7d.RequestsMeasure != apiv3.MeasureMeasured {
		t.Fatalf("expected 7d measured, got %+v", qEntry.Usage7d)
	}
}
