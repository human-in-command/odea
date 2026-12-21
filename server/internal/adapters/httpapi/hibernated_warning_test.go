package httpapi

import (
	"odea/server/internal/domain"
	"testing"
	"time"
)

func TestHibernatedSessionNoWarningOrUnreachable(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	hibSid := int64(101)
	liveSid := int64(102)

	t.Run("overview", func(t *testing.T) {
		var busy, listening, silent int
		b := &overviewSessionBuild{now: now, busy: &busy, listening: &listening, silent: &silent}

		hibRow := overviewSessRow{id: hibSid, lastSeenAt: now, hibernated: true}
		liveState, _ := b.sessionLiveState(hibRow, nil)
		if liveState != domain.SessionStateHibernated {
			t.Fatalf("overview hibernated state = %q, want %q", liveState, domain.SessionStateHibernated)
		}
		if got := b.sessionWarningCode(hibRow, true, false); got != nil {
			t.Fatalf("overview hibernated warningCode = %q, want nil", *got)
		}

		liveRow := overviewSessRow{id: liveSid, lastSeenAt: now}
		if got := b.sessionWarningCode(liveRow, true, false); got == nil || *got != string(domain.NoticeNoPushDeliverer) {
			t.Fatalf("overview live without deliverer warningCode = %v, want %q", got, domain.NoticeNoPushDeliverer)
		}
	})

}
