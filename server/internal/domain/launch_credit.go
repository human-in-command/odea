package domain

import (
	"math"
	"strings"
	"time"
)

// Money a provider measured, paced against its expiry (#3259).

const creditHorizon = 30 * 24 * time.Hour

func IsOneOffCredit(window string) bool {
	return IsAmountWindow(window) || strings.EqualFold(strings.TrimSpace(window), "credit")
}

func CreditRemaining(win QuotaWindow) *float64 {
	if win.Limit != nil && *win.Limit > 0 && win.Used != nil {
		left := math.Max(*win.Limit-*win.Used, 0)
		return &left
	}
	if IsAmountWindow(win.WindowName) {
		return win.Utilization
	}
	return nil
}

type launchReading struct {
	share    float64
	resetsAt *time.Time
	startsAt *time.Time
}

func readLaunchWindow(win QuotaWindow, now time.Time) (launchReading, bool) {
	if !IsOneOffCredit(win.WindowName) {
		if !WindowEnabled(win, now) {
			return launchReading{}, false
		}
		return launchReading{share: *win.Utilization, resetsAt: win.ResetsAt, startsAt: win.StartsAt}, true
	}
	left := CreditRemaining(win)
	if win.Utilization == nil || left == nil || math.IsNaN(*left) {
		return launchReading{}, false
	}
	expired := win.ResetsAt != nil && !now.IsZero() && !win.ResetsAt.After(now)
	if expired || *left <= 0 {
		return launchReading{share: 100}, true
	}
	if win.Limit == nil || *win.Limit <= 0 {
		return launchReading{}, false
	}
	share := (1 - math.Min(*left / *win.Limit, 1)) * 100
	return launchReading{share: share, resetsAt: win.ResetsAt, startsAt: win.StartsAt}, true
}

func paceWindowLength(name string, startsAt, resetsAt *time.Time) time.Duration {
	if !IsOneOffCredit(name) {
		return windowLength(name, resetsAt)
	}
	if resetsAt == nil {
		return 0
	}
	if startsAt != nil && resetsAt.After(*startsAt) {
		return resetsAt.Sub(*startsAt)
	}
	return creditHorizon
}
