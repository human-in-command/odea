package session

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

func TestPulseWakeupModeUsesEffectiveWakeMode(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

	t.Run("pulseWakeupJSON.mode uses EffectiveWakeMode including on_message", func(t *testing.T) {
		sctx := pulseSessionContext{
			now:       now,
			isOwned:   true,
			hasOutage: false,
		}
		hibernated := sessionports.PulseOpenSessionRow{
			SessionID:  30,
			Code:       "s30",
			Hibernated: true,
			WakeMode:   domain.WakeModePush,
			StartedAt:  now,
			LastSeenAt: now,
		}
		got, _ := buildPulseSessionJSON(hibernated, sctx)
		if got.Wakeup.Mode != domain.EffectiveWakeModeOnMessage {
			t.Fatalf("pulseWakeupJSON.Mode = %q, want %q", got.Wakeup.Mode, domain.EffectiveWakeModeOnMessage)
		}
		if !got.Wakeup.Mode.Valid() {
			t.Fatalf("pulseWakeupJSON.Mode %q is not Valid()", got.Wakeup.Mode)
		}
	})
}
