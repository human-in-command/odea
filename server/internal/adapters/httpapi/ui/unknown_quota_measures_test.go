package ui

import (
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func TestQuotaUsageSummaryKeepsUnknownApartFromZero(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	// Quota account usage summary propagates measure states.
	qEntry := &quotaAccountItem{}
	enrichQuotaAccountEntry(qEntry, 1, "google", nil, httpx.OwnerAccountUsageSummary{
		ByAccount: map[int64]httpx.AccountUsageSummary{
			1: {
				Last24h: httpx.AccountUsageBucket{Tokens: 500, CacheWriteReported: false, RequestsReported: false},
				Last7d:  httpx.AccountUsageBucket{Tokens: 500, CacheWriteReported: true, RequestsReported: true},
			},
		},
	}, now)
	if qEntry.Usage24h.CacheWriteMeasure != domain.UIMeasureNotReported || qEntry.Usage24h.RequestsMeasure != domain.UIMeasureNotReported {
		t.Fatalf("expected 24h not_reported, got %+v", qEntry.Usage24h)
	}
	if qEntry.Usage7d.CacheWriteMeasure != domain.UIMeasureMeasured || qEntry.Usage7d.RequestsMeasure != domain.UIMeasureMeasured {
		t.Fatalf("expected 7d measured, got %+v", qEntry.Usage7d)
	}

	// A summary that could not be read is not "not reported".
	enrichQuotaAccountEntry(qEntry, 1, "google", nil, httpx.OwnerAccountUsageSummary{Unreadable: true}, now)
	for _, got := range []domain.UIMeasureState{
		qEntry.Usage24h.CacheWriteMeasure, qEntry.Usage24h.RequestsMeasure,
		qEntry.Usage7d.CacheWriteMeasure, qEntry.Usage7d.RequestsMeasure,
	} {
		if got != domain.UIMeasureUnreadable {
			t.Fatalf("unread summary gives %q, want unreadable", got)
		}
	}
}
