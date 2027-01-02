package domain

import (
	"slices"
	"time"

	"odea/shared/apiv3"
)

type CrewPauseDiff struct {
	Upsert           []CrewAbsence
	Remove           []SeatKey
	RemoveIfUnlifted []SeatKey
	NewlyAlerted     []SeatKey
	ResumesAuto      bool
}

func (diff CrewPauseDiff) IsEmpty() bool {
	return len(diff.Upsert) == 0 && len(diff.Remove) == 0 && len(diff.RemoveIfUnlifted) == 0 && len(diff.NewlyAlerted) == 0
}

func EvaluateCrewLevelAbsences(
	plan StructurePlan,
	sessions []CrewSession,
	availableLevels map[CognitiveLevel]bool,
	current []CrewAbsence,
	now time.Time,
) CrewPauseDiff {
	if availableLevels == nil {
		return CrewPauseDiff{}
	}
	awakeBySeat := awakeSeats(sessions)
	curBySeat := make(map[SeatKey]CrewAbsence, len(current))
	hadUnlifted := false
	for _, absence := range current {
		curBySeat[absence.Seat] = absence
		if !absence.PauseLifted {
			hadUnlifted = true
		}
	}
	planSeats := make(map[SeatKey]Seat, len(plan.Seats))
	for _, seat := range plan.Seats {
		planSeats[seat.Key] = seat
	}

	var diff CrewPauseDiff
	for _, absence := range current {
		if _, ok := planSeats[absence.Seat]; !ok {
			diff.Remove = append(diff.Remove, absence.Seat)
		}
	}

	hasUnliftedAfter := false
	for _, seat := range plan.Seats {
		existing, hasExisting := curBySeat[seat.Key]
		if seat.Levels.Lowest == "" || awakeBySeat[seat.Key] {
			if hasExisting {
				diff.Remove = append(diff.Remove, seat.Key)
			}
			continue
		}
		if seatCanBeFilled(seat.Levels, availableLevels) {
			if hasExisting && !existing.PauseLifted {
				diff.RemoveIfUnlifted = append(diff.RemoveIfUnlifted, seat.Key)
			}
			continue
		}
		if diff.keepAbsent(seat.Key, existing, hasExisting, now) {
			hasUnliftedAfter = true
		}
	}
	diff.ResumesAuto = hadUnlifted && !hasUnliftedAfter
	return diff
}

func awakeSeats(sessions []CrewSession) map[SeatKey]bool {
	awake := make(map[SeatKey]bool, len(sessions))
	for _, session := range sessions {
		if session.Seat != "" && session.CanAnswer {
			awake[session.Seat] = true
		}
	}
	return awake
}

func (diff *CrewPauseDiff) keepAbsent(seat SeatKey, existing CrewAbsence, hasExisting bool, now time.Time) bool {
	if !hasExisting {
		diff.Upsert = append(diff.Upsert, CrewAbsence{Seat: seat, AbsentSince: now.UTC(), PauseLifted: false})
		diff.NewlyAlerted = append(diff.NewlyAlerted, seat)
		return true
	}
	if existing.PauseLifted {
		return false
	}
	if existing.AlertedAt == nil {
		diff.NewlyAlerted = append(diff.NewlyAlerted, seat)
	}
	return true
}

func ApplyCrewPauseDiff(current []CrewAbsence, diff CrewPauseDiff, alerted []SeatKey, alertedAt *time.Time) []CrewAbsence {
	next := make([]CrewAbsence, 0, len(current)+len(diff.Upsert))
	for _, absence := range current {
		if slices.Contains(diff.Remove, absence.Seat) {
			continue
		}
		if !absence.PauseLifted && slices.Contains(diff.RemoveIfUnlifted, absence.Seat) {
			continue
		}
		next = append(next, absence)
	}
	for _, up := range diff.Upsert {
		if !slices.ContainsFunc(next, func(existing CrewAbsence) bool { return existing.Seat == up.Seat }) {
			next = append(next, up)
		}
	}
	if alertedAt != nil && len(alerted) > 0 {
		stampedAt := alertedAt.UTC()
		for i := range next {
			if !next[i].PauseLifted && next[i].AlertedAt == nil && slices.Contains(alerted, next[i].Seat) {
				next[i].AlertedAt = &stampedAt
			}
		}
	}
	return next
}

func seatCanBeFilled(levels SeatLevels, availableLevels map[CognitiveLevel]bool) bool {
	for _, lv := range AllCognitiveLevels() {
		if levels.Admits(lv) && availableLevels[lv] {
			return true
		}
	}
	return false
}

func CheckCrewPauseAuthority(caller StructureCaller, plan StructurePlan, crew Crew, isResume, liftAbsence bool) *Refusal {
	if caller.IsOwner {
		if !isResume && crew.Mode != CrewBlocks {
			return Conflict(
				apiv3.CodeStructureRefuses,
				"An observing crew cannot be paused.",
				"Switch the crew to block mode first if you want to pause it.",
			)
		}
		return nil
	}
	if liftAbsence {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"Only the owner can lift an automatic pause on a missing required level.",
			"Ask the owner to lift the pause or lower the seat minimum.",
		)
	}
	if caller.IsLiaison {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"A liaison session cannot pause or resume a crew.",
			"Ask the owner.",
		)
	}
	if caller.CrewID != crew.ID || caller.Seat == "" {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"Only the owner or the top seat of this crew can pause or resume it.",
			"Ask the top seat or the owner.",
		)
	}
	seat, ok := plan.seat(caller.Seat)
	if !ok || seat.Above != "" {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"Only the owner or the top seat of this crew can pause or resume it.",
			"Ask the top seat or the owner.",
		)
	}
	if isResume && crew.PausedAt != nil {
		if crew.PausedBySeat == "" {
			return Forbidden(
				apiv3.CodeAccessDenied,
				"Only the owner can resume a crew paused by the owner.",
				"Ask the owner to resume the crew.",
			)
		}
		if crew.PausedBySeat != caller.Seat && !plan.isAbove(caller.Seat, crew.PausedBySeat) {
			return Forbidden(
				apiv3.CodeAccessDenied,
				"Only the owner or a seat above the one that paused the crew can resume it.",
				"Ask the owner or the seat that paused it.",
			)
		}
	}
	if !isResume && crew.Mode != CrewBlocks {
		return Conflict(
			apiv3.CodeStructureRefuses,
			"An observing crew cannot be paused.",
			"Switch the crew to block mode first if you want to pause it.",
		)
	}
	return nil
}

func CheckWakeupPauseAuthority(
	actor Actor,
	ownerUserID int64,
	threadHasCrew bool,
	caller StructureCaller,
	plan StructurePlan,
	threadCrewID int64,
	targetSeats []SeatKey,
	isResume bool,
	wakeupPaused bool,
	wakeupPausedBySeat SeatKey,
) *Refusal {
	if actor.Kind == ActorOperator {
		if ownerUserID > 0 && actor.UserID == ownerUserID {
			return nil
		}
		if ownerUserID == 0 && !threadHasCrew && actor.UserID > 0 {
			return nil
		}
	}
	inCrewAudience := actor.Kind == ActorSession && ownerUserID > 0 && actor.UserID == ownerUserID &&
		!caller.IsLiaison && threadCrewID != 0 && caller.CrewID == threadCrewID && caller.Seat != ""
	if !inCrewAudience {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"You cannot pause or resume this wake-up.",
			"Ask the owner.",
		)
	}
	seat, ok := plan.seat(caller.Seat)
	if !ok {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"You cannot pause or resume this wake-up.",
			"Ask the owner.",
		)
	}
	if !seatAuthorizesWakeupPause(plan, seat, targetSeats) {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"Only the owner or the seat above can pause or resume this wake-up.",
			"Ask the seat above or the owner.",
		)
	}
	if isResume && wakeupPaused {
		if wakeupPausedBySeat == "" {
			return Forbidden(
				apiv3.CodeAccessDenied,
				"Only the owner can resume a wake-up paused by the owner.",
				"Ask the owner to resume this wake-up.",
			)
		}
		if wakeupPausedBySeat != caller.Seat && !plan.isAbove(caller.Seat, wakeupPausedBySeat) {
			return Forbidden(
				apiv3.CodeAccessDenied,
				"Only the owner or a seat above the one that paused this wake-up can resume it.",
				"Ask the owner or the seat that paused it.",
			)
		}
	}
	return nil
}

func seatAuthorizesWakeupPause(plan StructurePlan, seat Seat, targetSeats []SeatKey) bool {
	var others []SeatKey
	selfPresent := false
	for _, target := range targetSeats {
		if target == "" {
			continue
		}
		if target == seat.Key {
			selfPresent = true
			continue
		}
		others = append(others, target)
	}
	if len(others) == 0 {
		if selfPresent {
			return false
		}
		return seat.Above == ""
	}
	for _, target := range others {
		if !plan.isAbove(seat.Key, target) {
			return false
		}
	}
	return true
}

func CrewResumeWakeupTargets(plan StructurePlan, seatSessions map[SeatKey][]int64, excludeSessionID int64) []int64 {
	var topTargets []int64
	topHeld := false
	for _, seat := range plan.Seats {
		if seat.Above == "" && len(seatSessions[seat.Key]) > 0 {
			topHeld = true
			topTargets = appendUniqueSessionIDs(topTargets, seatSessions[seat.Key], excludeSessionID)
		}
	}
	if topHeld {
		return topTargets
	}
	var targets []int64
	for _, seat := range plan.Seats {
		if len(seatSessions[seat.Key]) == 0 || hasHeldAncestor(plan, seat, seatSessions) {
			continue
		}
		targets = appendUniqueSessionIDs(targets, seatSessions[seat.Key], excludeSessionID)
	}
	return targets
}

func hasHeldAncestor(plan StructurePlan, seat Seat, seatSessions map[SeatKey][]int64) bool {
	cur := seat.Above
	for range len(plan.Seats) {
		if cur == "" {
			return false
		}
		parent, found := plan.seat(cur)
		if !found {
			return false
		}
		if len(seatSessions[parent.Key]) > 0 {
			return true
		}
		cur = parent.Above
	}
	return false
}

func appendUniqueSessionIDs(dst, src []int64, excludeSessionID int64) []int64 {
	for _, sessionID := range src {
		if sessionID <= 0 || sessionID == excludeSessionID || slices.Contains(dst, sessionID) {
			continue
		}
		dst = append(dst, sessionID)
	}
	return dst
}

func CrewResumeWakeupLine(crewName string) string {
	name := OneLine(crewName, 80)
	if name == "" {
		name = "crew"
	}
	return `Crew "` + name + `" has resumed. Continue any work held by the pause; if nothing was waiting, stay quiet.`
}
