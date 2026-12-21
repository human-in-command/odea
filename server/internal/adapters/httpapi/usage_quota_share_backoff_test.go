package httpapi

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

func TestEnrichQuotaAccountEntryBackoffAndUsageSummaries(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC)
	st := domain.AdvanceAccountBackoff(nil, "HTTP 503", now.Add(-2*time.Minute), nil)
	caps := domain.WriteAccountBackoff([]byte(`{"plan":"free"}`), &st)

	summary := sessionports.OwnerAccountUsageSummary{
		ByAccount: map[int64]sessionports.AccountUsageSummary{
			5: {
				Last24h: sessionports.AccountUsageBucket{Tokens: 308000, Requests: 32, Sessions: 4},
				Last7d:  sessionports.AccountUsageBucket{Tokens: 1120000, Requests: 118, Sessions: 15},
				Daily7d: [7]int64{10, 20, 30, 40, 50, 60, 308000},
			},
		},
		ByProvider: map[string]sessionports.AccountUsageSummary{},
	}

	entry := &uiQuotaAccountItem{}
	enrichQuotaAccountEntry(entry, 5, "opencode", caps, summary, now)

	if entry.RetryAt == nil || entry.RetryAttempt != 1 || entry.RetryReason == nil || *entry.RetryReason != "HTTP 503" {
		t.Fatalf("unexpected retry fields: %+v", entry)
	}
	if entry.Usage24h.Tokens != 308000 || entry.Usage24h.Requests != 32 {
		t.Fatalf("unexpected usage_24h: %+v", entry.Usage24h)
	}
	if entry.Usage7d.Tokens != 1120000 {
		t.Fatalf("unexpected usage_7d: %+v", entry.Usage7d)
	}
	if len(entry.Usage7d.Daily) != 7 || entry.Usage7d.Daily[6] != 308000 {
		t.Fatalf("unexpected usage_7d.daily: %+v", entry.Usage7d.Daily)
	}
}
