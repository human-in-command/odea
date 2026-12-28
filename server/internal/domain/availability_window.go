package domain

import "time"

const quotaWindowGoneAfter = 6 * time.Hour

type AvailabilityWindow struct {
	Scope      string
	Share      *float64
	ResetsAt   *time.Time
	MeasuredAt time.Time
	Source     string
}

func hasMeter(windows []AvailabilityWindow) bool {
	for _, w := range windows {
		if w.Source != QuotaSourceOutOfCredit {
			return true
		}
	}
	return false
}

func mainScopeState(windows []AvailabilityWindow, now time.Time) (AvailabilityReason, *time.Time) {
	var newest time.Time
	for _, w := range windows {
		if w.MeasuredAt.After(newest) {
			newest = w.MeasuredAt
		}
	}
	var scope *string
	reason := AvailabilityReady
	var resetsAt *time.Time
	for _, w := range windows {
		if newest.Sub(w.MeasuredAt) > quotaWindowGoneAfter || w.ResetsAt != nil && !w.ResetsAt.After(now) {
			continue
		}
		if scope == nil {
			scope = &w.Scope
		}
		if w.Scope != *scope || w.Share == nil {
			continue
		}
		switch {
		case *w.Share >= WallThreshold:
			reason = AvailabilityFull
			if w.ResetsAt != nil && (resetsAt == nil || w.ResetsAt.Before(*resetsAt)) {
				resetsAt = w.ResetsAt
			}
		case *w.Share >= NearlyFull && reason == AvailabilityReady:
			reason = AvailabilityNearlyFull
		}
	}
	return reason, resetsAt
}
