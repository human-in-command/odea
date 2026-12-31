package toolaccounts

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestNewPeriodLiftsItsQuotaOnly(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	pause := domain.AccountBackoff{N: 1, Until: now.Add(time.Hour), Reason: "usage limit", At: now.Add(-time.Hour)}
	caps := domain.WriteAccountBackoff(domain.WriteAccountBackoff(nil, "gemini", &pause), "claude-gpt", &pause)
	started := now.Add(-time.Minute)
	caps, lifted := liftPause(caps, []ConnectorToolAccountQuotaInput{{Scope: "gemini", Window: "5h", StartsAt: &started}}, now)
	if !lifted || domain.ReadAccountBackoff(caps, "gemini") != nil || domain.ReadAccountBackoff(caps, "claude-gpt") == nil {
		t.Errorf("lifted=%v caps=%s", lifted, caps)
	}
}
