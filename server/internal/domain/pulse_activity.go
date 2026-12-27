package domain

import (
	"math"
	"time"

	"odea/shared/apiv3"
)

// DefaultPulseActivityWindow is the default lookback window for pulse activity rates.
const DefaultPulseActivityWindow = time.Hour

const minPulseActivityRateDuration = time.Minute

// PulseSessionActivityInput holds raw per-session activity counts.
type PulseSessionActivityInput struct {
	SessionID              int64
	StartedAt              time.Time
	OpenThreads            int
	ActiveOpenThreads      int
	Interlocutors          int
	MessagesSent           int
	MessagesReceived       int
	WindowMessagesSent     int
	WindowMessagesReceived int
}

// ComputePulseSessionActivity computes the PulseSessionActivity summary and rate.
func ComputePulseSessionActivity(now time.Time, window time.Duration, in PulseSessionActivityInput) apiv3.PulseSessionActivity {
	if window <= 0 {
		window = DefaultPulseActivityWindow
	}
	openThreads := clampNonNegativeInt(in.OpenThreads)
	activeOpenThreads := clampNonNegativeInt(in.ActiveOpenThreads)
	interlocutors := clampNonNegativeInt(in.Interlocutors)
	sent := clampNonNegativeInt(in.MessagesSent)
	recv := clampNonNegativeInt(in.MessagesReceived)
	winSent := clampNonNegativeInt(in.WindowMessagesSent)
	winRecv := clampNonNegativeInt(in.WindowMessagesReceived)

	effective := window
	if !in.StartedAt.IsZero() && now.After(in.StartedAt) {
		elapsed := now.Sub(in.StartedAt)
		if elapsed < window {
			effective = elapsed
			if effective < minPulseActivityRateDuration {
				effective = minPulseActivityRateDuration
			}
		}
	}

	winTotal := winSent + winRecv
	rate := float64(winTotal) / effective.Hours()
	roundedRate := math.Round(rate*10) / 10

	return apiv3.PulseSessionActivity{
		OpenThreads:            openThreads,
		ActiveOpenThreads:      activeOpenThreads,
		Interlocutors:          interlocutors,
		MessagesSent:           sent,
		MessagesReceived:       recv,
		WindowS:                int(window.Seconds()),
		WindowMessagesSent:     winSent,
		WindowMessagesReceived: winRecv,
		MessagesPerHour:        roundedRate,
	}
}

func clampNonNegativeInt(v int) int {
	if v < 0 {
		return 0
	}
	return v
}
