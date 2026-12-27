package ui

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestQuotaAllowanceItemsPauseOnlyTheRefusedQuota(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	caps := domain.WriteAccountBackoff(nil, "gemini", &domain.AccountBackoff{N: 1, Until: now.Add(time.Hour), At: now})

	items := quotaAllowanceItems([]domain.SubscriptionAllowance{
		{QuotaKey: "gemini", Kind: domain.AllowanceKindPlan},
		{QuotaKey: "claude", Kind: domain.AllowanceKindPlan},
	}, caps, now)

	if items[0].State != domain.AllowanceStatePaused || items[0].RetryAt == nil {
		t.Errorf("refused quota: state %q, retry %v, want paused with a retry time", items[0].State, items[0].RetryAt)
	}
	if items[1].State == domain.AllowanceStatePaused || items[1].RetryAt != nil {
		t.Errorf("other quota: state %q, retry %v, want no pause", items[1].State, items[1].RetryAt)
	}
}
