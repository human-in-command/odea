package domain

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type PlanWakeupRecord struct {
	ID              int64
	Body            string
	FirstFireAt     time.Time
	IntervalSeconds *int
	Days            string
	NextFireAt      *time.Time
	Seats           []SeatKey
	State           WakeupState
	PausedAt        *time.Time
	PausedBySeat    SeatKey
}

func planWeekdaysMask(days []PlanWeekday) (string, map[int]bool) {
	toISO := map[PlanWeekday]int{
		PlanMonday: 1, PlanTuesday: 2, PlanWednesday: 3, PlanThursday: 4,
		PlanFriday: 5, PlanSaturday: 6, PlanSunday: 7,
	}
	allowed := make(map[int]bool, len(days))
	for _, day := range days {
		if iso, ok := toISO[day]; ok {
			allowed[iso] = true
		}
	}
	if len(allowed) == 0 {
		return "", allowed
	}
	sorted := make([]int, 0, len(allowed))
	for iso := range allowed {
		sorted = append(sorted, iso)
	}
	sort.Ints(sorted)
	parts := make([]string, len(sorted))
	for i, iso := range sorted {
		parts[i] = strconv.Itoa(iso)
	}
	return strings.Join(parts, ","), allowed
}

func PlanWeekdayCSV(days []PlanWeekday) string {
	csv, _ := planWeekdaysMask(days)
	return csv
}

func ScheduleStandingPlanWakeup(crewID, threadID int64, crewName string, planWakeup PlanWakeup, now time.Time, loc *time.Location) Wakeup {
	nowUTC := now.UTC()
	loc = LocationOrUTC(loc)
	seats := slices.Clone(planWakeup.Seats)
	var targetCrewID *int64
	if len(seats) > 0 {
		targetCrewID = &crewID
	}
	body := FillCrewName(planWakeup.Text, crewName)
	if planWakeup.Every != 0 {
		sec := int(time.Duration(planWakeup.Every).Seconds())
		firstFire := nowUTC.Add(time.Duration(planWakeup.Every))
		nextFire := firstFire
		return Wakeup{
			ThreadID:        threadID,
			Body:            body,
			FirstFireAt:     firstFire,
			IntervalSeconds: &sec,
			NextFireAt:      &nextFire,
			SetAt:           nowUTC,
			State:           string(WakeupStateActive),
			TargetCrewID:    targetCrewID,
			TargetSeats:     seats,
		}
	}
	daysCSV, allowed := planWeekdaysMask(planWakeup.Days)
	firstFire, _ := wakeupFirstFire("", planWakeup.At, "", allowed, loc, nowUTC, nowUTC.In(loc))
	nextFire := firstFire
	return Wakeup{
		ThreadID:     threadID,
		Body:         body,
		FirstFireAt:  firstFire,
		Days:         daysCSV,
		NextFireAt:   &nextFire,
		SetAt:        nowUTC,
		State:        string(WakeupStateActive),
		TargetCrewID: targetCrewID,
		TargetSeats:  seats,
	}
}

func isSamePlanWakeup(existing PlanWakeupRecord, desired PlanWakeup, crewName string, loc *time.Location) bool {
	if existing.Body != FillCrewName(desired.Text, crewName) || !isSameSet(existing.Seats, desired.Seats) {
		return false
	}
	if desired.Every != 0 {
		sec := int(time.Duration(desired.Every).Seconds())
		return existing.IntervalSeconds != nil && *existing.IntervalSeconds == sec && existing.Days == ""
	}
	if len(desired.Days) > 0 {
		if existing.IntervalSeconds != nil || existing.Days != PlanWeekdayCSV(desired.Days) {
			return false
		}
		hour, minute, ok := parseClockHHMM(desired.At)
		if !ok {
			return false
		}
		loc = LocationOrUTC(loc)
		return existing.FirstFireAt.In(loc).Format("15:04") == fmt.Sprintf("%02d:%02d", hour, minute)
	}
	return false
}

func isSamePlanWakeupSpec(first, second PlanWakeup, crewName string) bool {
	if FillCrewName(first.Text, crewName) != FillCrewName(second.Text, crewName) || !isSameSet(first.Seats, second.Seats) {
		return false
	}
	if first.Every != 0 || second.Every != 0 {
		return first.Every != 0 && second.Every != 0 &&
			int(time.Duration(first.Every).Seconds()) == int(time.Duration(second.Every).Seconds()) &&
			len(first.Days) == 0 && len(second.Days) == 0
	}
	if len(first.Days) > 0 && len(second.Days) > 0 {
		if PlanWeekdayCSV(first.Days) != PlanWeekdayCSV(second.Days) {
			return false
		}
		ha, ma, oka := parseClockHHMM(first.At)
		hb, mb, okb := parseClockHHMM(second.At)
		return oka && okb && ha == hb && ma == mb
	}
	return false
}

func matchDesiredPlanWakeup(cur PlanWakeupRecord, desired []PlanWakeup, matched []bool, crewName string, loc *time.Location) int {
	for idx, want := range desired {
		if !matched[idx] && isSamePlanWakeup(cur, want, crewName, loc) {
			return idx
		}
	}
	return -1
}

func matchFormerPlanWakeup(want PlanWakeup, former []PlanWakeup, matched []bool, crewName string) bool {
	for idx, prev := range former {
		if !matched[idx] && isSamePlanWakeupSpec(prev, want, crewName) {
			matched[idx] = true
			return true
		}
	}
	return false
}

func wasWithdrawnPlanWakeup(want PlanWakeup, existing []PlanWakeupRecord, used []bool, crewName string, loc *time.Location) bool {
	for idx, cur := range existing {
		if !used[idx] && isSamePlanWakeup(cur, want, crewName, loc) {
			used[idx] = true
			return cur.State == WakeupStateWithdrawn
		}
	}
	return false
}

func SettlePlanWakeups(crewID, threadID int64, crewName string, existing []PlanWakeupRecord, former, desired []PlanWakeup, now time.Time, loc *time.Location) PlanWakeupsChange {
	var change PlanWakeupsChange
	matchedDesired := make([]bool, len(desired))
	usedExisting := make([]bool, len(existing))
	for existingIdx, cur := range existing {
		if cur.State != WakeupStateActive {
			continue
		}
		found := matchDesiredPlanWakeup(cur, desired, matchedDesired, crewName, loc)
		if found >= 0 {
			matchedDesired[found] = true
			usedExisting[existingIdx] = true
			change.KeepIDs = append(change.KeepIDs, cur.ID)
		} else {
			change.StopIDs = append(change.StopIDs, cur.ID)
		}
	}
	matchedFormer := make([]bool, len(former))
	for desiredIdx, want := range desired {
		if matchedDesired[desiredIdx] {
			continue
		}
		if matchFormerPlanWakeup(want, former, matchedFormer, crewName) &&
			wasWithdrawnPlanWakeup(want, existing, usedExisting, crewName, loc) {
			continue
		}
		change.Create = append(change.Create, ScheduleStandingPlanWakeup(crewID, threadID, crewName, want, now, loc))
	}
	return change
}

func TransferPlanWakeups(crewID, threadID int64, crewName string, replaced []PlanWakeupRecord, desired []PlanWakeup, now time.Time, loc *time.Location) []Wakeup {
	nowUTC := now.UTC()
	used := make([]bool, len(replaced))
	var out []Wakeup
	for _, want := range desired {
		matchIdx := -1
		for idx, existing := range replaced {
			if used[idx] {
				continue
			}
			if existing.State != WakeupStateActive && existing.State != WakeupStateWithdrawn {
				continue
			}
			if isSamePlanWakeup(existing, want, crewName, loc) {
				matchIdx = idx
				break
			}
		}
		if matchIdx < 0 {
			continue
		}
		used[matchIdx] = true
		existing := replaced[matchIdx]
		transferred := ScheduleStandingPlanWakeup(crewID, threadID, crewName, want, nowUTC, loc)
		transferred.FirstFireAt = existing.FirstFireAt
		if existing.State == WakeupStateActive {
			transferred.PausedAt, transferred.PausedBySeat = existing.PausedAt, existing.PausedBySeat
			if existing.NextFireAt != nil {
				nextFire := *existing.NextFireAt
				transferred.NextFireAt = &nextFire
			}
		} else {
			finishedAt := nowUTC
			transferred.State = string(WakeupStateWithdrawn)
			transferred.NextFireAt = nil
			transferred.FinishedAt = &finishedAt
			transferred.EndReason = "withdrawn"
		}
		out = append(out, transferred)
	}
	return out
}
