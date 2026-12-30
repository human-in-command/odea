package domain

import "time"

type UpdateCheckRecord struct {
	AttemptedAt  time.Time         `json:"attempted_at,omitzero"`
	CheckedAt    time.Time         `json:"checked_at,omitzero"`
	FailingSince time.Time         `json:"failing_since,omitzero"`
	Latest       *PublishedRelease `json:"latest,omitempty"`
}

func (r UpdateCheckRecord) Due(now time.Time) bool {
	return r.AttemptedAt.IsZero() || now.Sub(r.AttemptedAt) >= UpdateCheckPeriod
}

func (r UpdateCheckRecord) Attempted(now time.Time) UpdateCheckRecord {
	r.AttemptedAt = now
	return r
}

func (r UpdateCheckRecord) Succeeded(now time.Time, latest PublishedRelease) UpdateCheckRecord {
	r.CheckedAt, r.FailingSince, r.Latest = now, time.Time{}, &latest
	return r
}

func (r UpdateCheckRecord) Failed(now time.Time) UpdateCheckRecord {
	if r.FailingSince.IsZero() {
		r.FailingSince = now
	}
	return r
}
