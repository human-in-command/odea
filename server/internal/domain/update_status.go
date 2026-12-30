package domain

import "time"

type UpdateStatus struct {
	State        UpdateCheckState
	CheckedAt    time.Time
	FailingSince time.Time
	Release      *PublishedRelease
}

func EvaluateUpdate(enabled bool, currentVersion string, record UpdateCheckRecord, now time.Time) UpdateStatus {
	if !enabled {
		return UpdateStatus{State: UpdateCheckDisabled}
	}
	status := UpdateStatus{State: UpdateCheckUnchecked, CheckedAt: record.CheckedAt}
	current, comparable := parseReleaseVersion(currentVersion)
	newer := false
	if record.Latest != nil {
		latest, ok := parseReleaseVersion(record.Latest.Version)
		newer = ok && comparable && latest.newerThan(current)
		if newer || !comparable {
			status.Release = record.Latest
		}
	}
	switch {
	case !record.FailingSince.IsZero():
		status.State, status.FailingSince = UpdateCheckUnavailable, record.FailingSince
	case record.Latest == nil:
	case now.Sub(record.CheckedAt) > UpdateCheckStaleAfter:
		status.State, status.FailingSince = UpdateCheckUnavailable, record.CheckedAt
	case !comparable:
		status.State = UpdateCheckNotComparable
	case newer:
		status.State = UpdateCheckAvailable
	default:
		status.State = UpdateCheckUpToDate
	}
	return status
}
