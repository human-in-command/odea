package domain

import "time"

const (
	ReminderDelayHour = "1h"
	ReminderDelayDay  = "1d"
	ReminderDelayWeek = "1w"
)

type ReminderRank string

const (
	ReminderRankNormal ReminderRank = "normal"
	ReminderRankHidden ReminderRank = "hidden"
	ReminderRankTop    ReminderRank = "top"
)

func ReminderDelayDuration(delay string) (time.Duration, bool) {
	switch delay {
	case ReminderDelayHour:
		return time.Hour, true
	case ReminderDelayDay:
		return 24 * time.Hour, true
	case ReminderDelayWeek:
		return 7 * 24 * time.Hour, true
	}
	return 0, false
}

func ReminderRankAt(remindAt *time.Time, now time.Time) ReminderRank {
	if remindAt == nil {
		return ReminderRankNormal
	}
	if remindAt.After(now) {
		return ReminderRankHidden
	}
	return ReminderRankTop
}
