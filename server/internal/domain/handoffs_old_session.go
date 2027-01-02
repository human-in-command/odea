package domain

import (
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

func HandedOverSessionRefusal() *Refusal {
	return Conflict(
		apiv3.CodeHandoffCompleted,
		"You handed over, end your turn.",
		"Stop acting in Odea; your successor session now owns the work.",
	)
}

func CheckHandedOverSessionRoute(actor Actor, method, path string) *Refusal {
	if actor.Kind != ActorSession || !actor.SessionHandedOver {
		return nil
	}
	if isSelfSessionCloseRoute(method, path, actor.SessionID) {
		return nil
	}
	return HandedOverSessionRefusal()
}

func isSelfSessionCloseRoute(method, path string, sessionID int64) bool {
	if method != "DELETE" || sessionID <= 0 {
		return false
	}
	rawID, ok := strings.CutPrefix(path, "/api/v3/sessions/")
	if !ok || rawID == "" || strings.Contains(rawID, "/") {
		return false
	}
	parsed, err := strconv.ParseInt(rawID, 10, 64)
	return err == nil && parsed == sessionID
}

func HandoffSoftEndShouldWaitFor(inTurn bool, pendingSince *time.Time, maxWait time.Duration, now time.Time) bool {
	if !inTurn {
		return false
	}
	if pendingSince == nil || pendingSince.IsZero() {
		return true
	}
	if maxWait <= 0 {
		maxWait = HandoffSoftEndMax
	}
	return now.Before(pendingSince.Add(maxWait))
}

func HandoffPendingEndNeedsWait(
	sessionEnded, launchedByOdea, immediateEnd, inTurn bool,
	waitSince time.Time,
	maxWait time.Duration,
	now time.Time,
) bool {
	if sessionEnded || !launchedByOdea || immediateEnd {
		return false
	}
	return HandoffSoftEndShouldWaitFor(inTurn, &waitSince, maxWait, now)
}
