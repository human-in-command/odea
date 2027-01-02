package domain

import (
	"strconv"
	"strings"
	"time"
)

const (
	DefaultWakeupsPaused = false

	// So they fire once without creating a simultaneous burst.
	WakeupResumeOneShotStagger = 10 * time.Second

	WakeupEndReasonEndedDuringPause  = "ended_during_pause"
	WakeupEndReasonMissedDuringPause = "missed_during_pause"
)

type PausedWakeup struct {
	ID              int64
	FirstFireAt     time.Time
	IntervalSeconds *int
	Days            string
	EndsAt          *time.Time
	NextFireAt      time.Time
}

type WakeupResumeActionKind string

const (
	WakeupResumeReschedule   WakeupResumeActionKind = "reschedule"
	WakeupResumeStop         WakeupResumeActionKind = "stop"
	WakeupResumeReportMissed WakeupResumeActionKind = "report_missed"
)

type WakeupResumeAction struct {
	ID          int64
	Kind        WakeupResumeActionKind
	NextFireAt  *time.Time
	MissedDueAt *time.Time
	EndReason   string
}

func ComputeNextWakeupFire(
	firstFireAt time.Time,
	intervalSeconds *int,
	days string,
	endsAt *time.Time,
	now time.Time,
	loc *time.Location,
) *time.Time {
	nowUTC := now.UTC()

	if intervalSeconds != nil && *intervalSeconds > 0 {
		step := time.Duration(*intervalSeconds) * time.Second
		next := firstFireAt.UTC()
		if !next.After(nowUTC) {
			elapsed := nowUTC.Sub(next)
			jumps := elapsed/step + 1
			next = next.Add(jumps * step)
		}
		if endsAt != nil && next.After(endsAt.UTC()) {
			return nil
		}
		return &next
	}

	if strings.TrimSpace(days) != "" {
		allowed := parseWakeupDayNumbers(days)
		if len(allowed) == 0 {
			return nil
		}
		loc = LocationOrUTC(loc)
		nowLocal := nowUTC.In(loc)
		refLocal := firstFireAt.UTC().In(loc)
		for offset := 0; offset <= 14; offset++ {
			candLocal := time.Date(
				nowLocal.Year(), nowLocal.Month(), nowLocal.Day()+offset,
				refLocal.Hour(), refLocal.Minute(), refLocal.Second(), 0, loc,
			)
			candUTC := candLocal.UTC()
			if !candUTC.After(nowUTC) {
				continue
			}
			if endsAt != nil && candUTC.After(endsAt.UTC()) {
				return nil
			}
			iso := int(candLocal.Weekday())
			if iso == 0 {
				iso = 7
			}
			if allowed[iso] {
				return &candUTC
			}
		}
		return nil
	}

	return nil
}

func PlanWakeupsResume(overdue []PausedWakeup, now time.Time, loc *time.Location) []WakeupResumeAction {
	if len(overdue) == 0 {
		return nil
	}
	nowUTC := now.UTC()
	actions := make([]WakeupResumeAction, 0, len(overdue))
	oneShotIdx := 0

	for _, w := range overdue {
		if w.NextFireAt.UTC().After(nowUTC) {
			continue
		}
		isRecurring := (w.IntervalSeconds != nil && *w.IntervalSeconds > 0) || strings.TrimSpace(w.Days) != ""
		if isRecurring {
			next := ComputeNextWakeupFire(w.FirstFireAt, w.IntervalSeconds, w.Days, w.EndsAt, nowUTC, loc)
			if next == nil {
				actions = append(actions, WakeupResumeAction{
					ID:        w.ID,
					Kind:      WakeupResumeStop,
					EndReason: WakeupEndReasonEndedDuringPause,
				})
				continue
			}
			actions = append(actions, WakeupResumeAction{
				ID:         w.ID,
				Kind:       WakeupResumeReschedule,
				NextFireAt: next,
			})
			continue
		}

		staggered := nowUTC.Add(time.Duration(oneShotIdx) * WakeupResumeOneShotStagger)
		oneShotIdx++
		actions = append(actions, WakeupResumeAction{
			ID:         w.ID,
			Kind:       WakeupResumeReschedule,
			NextFireAt: &staggered,
		})
	}
	return actions
}

func PlanPausedWakeupsResume(overdue []PausedWakeup, now time.Time, loc *time.Location) []WakeupResumeAction {
	if len(overdue) == 0 {
		return nil
	}
	nowUTC := now.UTC()
	actions := make([]WakeupResumeAction, 0, len(overdue))
	for _, w := range overdue {
		if w.NextFireAt.UTC().After(nowUTC) {
			continue
		}
		isRecurring := (w.IntervalSeconds != nil && *w.IntervalSeconds > 0) || strings.TrimSpace(w.Days) != ""
		if isRecurring {
			next := ComputeNextWakeupFire(w.FirstFireAt, w.IntervalSeconds, w.Days, w.EndsAt, nowUTC, loc)
			if next == nil {
				actions = append(actions, WakeupResumeAction{
					ID:        w.ID,
					Kind:      WakeupResumeStop,
					EndReason: WakeupEndReasonEndedDuringPause,
				})
				continue
			}
			actions = append(actions, WakeupResumeAction{
				ID:         w.ID,
				Kind:       WakeupResumeReschedule,
				NextFireAt: next,
			})
			continue
		}
		due := w.NextFireAt.UTC()
		actions = append(actions, WakeupResumeAction{
			ID:          w.ID,
			Kind:        WakeupResumeReportMissed,
			MissedDueAt: &due,
			EndReason:   WakeupEndReasonMissedDuringPause,
		})
	}
	return actions
}

func WakeupMissedDuringPauseContent(number int, dueAt time.Time, body string) string {
	return "Wake-up #" + strconv.Itoa(number) + " was missed during pause (was due " + dueAt.UTC().Format(time.RFC3339) + "): " + strings.TrimSpace(body)
}

func parseWakeupDayNumbers(csv string) map[int]bool {
	out := make(map[int]bool)
	for _, part := range strings.Split(csv, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if v, err := strconv.Atoi(part); err == nil && v >= 1 && v <= 7 {
			out[v] = true
		}
	}
	return out
}
