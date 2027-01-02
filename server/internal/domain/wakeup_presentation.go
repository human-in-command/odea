package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type WakeupPresentation struct {
	NextLabel     *string
	EndLabel      string
	FinishedLabel *string
	MaxTimes      int
	Cadence       string
	Recurrence    *string
}

func FormatWakeupClockLabel(target, now time.Time, loc *time.Location) string {
	loc = LocationOrUTC(loc)
	targetLoc := target.In(loc)
	nowLoc := now.In(loc)
	if targetLoc.Year() == nowLoc.Year() && targetLoc.YearDay() == nowLoc.YearDay() {
		return targetLoc.Format("15:04")
	}
	if targetLoc.Year() != nowLoc.Year() {
		return targetLoc.Format("02/01/2006 15:04")
	}
	return targetLoc.Format("02/01 15:04")
}

const WakeupEndlessEndLabel = "while the thread is open"

func BuildWakeupPresentation(now, firstAt time.Time, endsAt *time.Time, intervalSec *int, days string, nextAt, finishedAt *time.Time, loc *time.Location) WakeupPresentation {
	loc = LocationOrUTC(loc)
	var nextLabel *string
	if nextAt != nil {
		label := FormatWakeupClockLabel(*nextAt, now, loc)
		nextLabel = &label
	}
	endLabel := WakeupEndlessEndLabel
	if endsAt != nil {
		endLabel = FormatWakeupClockLabel(*endsAt, now, loc)
	}
	var finishedLabel *string
	if finishedAt != nil {
		label := FormatWakeupClockLabel(*finishedAt, now, loc)
		finishedLabel = &label
	}
	firstLabel := FormatWakeupClockLabel(firstAt, now, loc)
	maxTimes := 1
	var cadence string
	var recurrence *string

	daysTrim := strings.TrimSpace(days)
	switch {
	case intervalSec != nil && *intervalSec > 0:
		cadence, maxTimes = wakeupIntervalCadence(firstAt, endsAt, *intervalSec, firstLabel, endLabel)
		rec := cadence
		recurrence = &rec
	case daysTrim != "":
		cadence, maxTimes = wakeupDaysCadence(firstAt, endsAt, daysTrim, loc, endLabel)
		rec := cadence
		recurrence = &rec
	default:
		firstLoc := firstAt.In(loc)
		nowLoc := now.In(loc)
		if firstLoc.Year() == nowLoc.Year() && firstLoc.YearDay() == nowLoc.YearDay() {
			cadence = "once, at " + firstLoc.Format("15:04")
		} else {
			cadence = "once, on " + firstLabel
		}
	}

	return WakeupPresentation{
		NextLabel:     nextLabel,
		EndLabel:      endLabel,
		FinishedLabel: finishedLabel,
		MaxTimes:      maxTimes,
		Cadence:       cadence,
		Recurrence:    recurrence,
	}
}

func SummarizeWakeupBody(body string, maxRunes int) string {
	collapsed := strings.Join(strings.Fields(body), " ")
	if maxRunes <= 0 || utf8.RuneCountInString(collapsed) <= maxRunes {
		return collapsed
	}
	runes := []rune(collapsed)
	if maxRunes == 1 {
		return "…"
	}
	return strings.TrimRight(string(runes[:maxRunes-1]), " ") + "…"
}

func wakeupIntervalCadence(firstAt time.Time, endsAt *time.Time, intervalSec int, firstLabel, endLabel string) (string, int) {
	if endsAt == nil {
		cadence := fmt.Sprintf("every %s, from %s (%s)", formatWakeupInterval(intervalSec), firstLabel, endLabel)
		return cadence, 0
	}
	maxTimes := 1
	if endsAt.After(firstAt) {
		maxTimes = 1 + int(endsAt.Sub(firstAt).Seconds())/intervalSec
	}
	if maxTimes < 1 {
		maxTimes = 1
	}
	occ := "occurrence"
	if maxTimes > 1 {
		occ = "occurrences"
	}
	cadence := fmt.Sprintf("every %s, from %s to %s (at most %d %s)",
		formatWakeupInterval(intervalSec), firstLabel, endLabel, maxTimes, occ)
	return cadence, maxTimes
}

func wakeupDaysCadence(firstAt time.Time, endsAt *time.Time, daysTrim string, loc *time.Location, endLabel string) (string, int) {
	wdSet := parseWakeupWeekdaySet(daysTrim)
	if endsAt == nil {
		cadence := fmt.Sprintf("every %s at %s (%s)", wakeupDaysLabel(wdSet), firstAt.In(loc).Format("15:04"), endLabel)
		return cadence, 0
	}
	maxTimes := 1
	if len(wdSet) > 0 && !endsAt.Before(firstAt) {
		count := 0
		cur := firstAt.In(loc)
		endLoc := endsAt.In(loc)
		for !cur.After(endLoc) && count < 10000 {
			if wdSet[cur.Weekday()] {
				count++
			}
			cur = cur.AddDate(0, 0, 1)
		}
		if count > 0 {
			maxTimes = count
		}
	}
	occ := "occurrence"
	if maxTimes > 1 {
		occ = "occurrences"
	}
	cadence := fmt.Sprintf("every %s at %s, until %s (at most %d %s)",
		wakeupDaysLabel(wdSet), firstAt.In(loc).Format("15:04"), endLabel, maxTimes, occ)
	return cadence, maxTimes
}

func wakeupDaysLabel(set map[time.Weekday]bool) string {
	weekend := set[time.Saturday] && set[time.Sunday]
	switch {
	case len(set) == 7:
		return "day"
	case len(set) == 5 && !set[time.Saturday] && !set[time.Sunday]:
		return "weekday (Mon-Fri)"
	case len(set) == 2 && weekend:
		return "Sat and Sun"
	}
	var names []string
	for idx := 1; idx <= 7; idx++ {
		if day := time.Weekday(idx % 7); set[day] {
			names = append(names, day.String()[:3])
		}
	}
	return strings.Join(names, ", ")
}

func formatWakeupInterval(seconds int) string {
	if seconds <= 0 {
		return ""
	}
	if seconds%86400 == 0 {
		days := seconds / 86400
		if days == 1 {
			return "1 day"
		}
		return fmt.Sprintf("%d days", days)
	}
	if seconds%3600 == 0 {
		hours := seconds / 3600
		if hours == 1 {
			return "1h"
		}
		return fmt.Sprintf("%dh", hours)
	}
	if seconds%60 == 0 {
		mins := seconds / 60
		return fmt.Sprintf("%d min", mins)
	}
	return fmt.Sprintf("%ds", seconds)
}

func parseWakeupWeekdaySet(days string) map[time.Weekday]bool {
	out := make(map[time.Weekday]bool)
	for _, tok := range strings.Split(strings.ToLower(days), ",") {
		switch strings.TrimSpace(tok) {
		case "1", "mon", "monday", "lun", "lundi":
			out[time.Monday] = true
		case "2", "tue", "tuesday", "mar", "mardi":
			out[time.Tuesday] = true
		case "3", "wed", "wednesday", "mer", "mercredi":
			out[time.Wednesday] = true
		case "4", "thu", "thursday", "jeu", "jeudi":
			out[time.Thursday] = true
		case "5", "fri", "friday", "ven", "vendredi":
			out[time.Friday] = true
		case "6", "sat", "saturday", "sam", "samedi":
			out[time.Saturday] = true
		case "7", "sun", "sunday", "dim", "dimanche":
			out[time.Sunday] = true
		}
	}
	return out
}
