package domain

import "time"

type RequestFollowupRequest struct {
	MessageID    int64
	ThreadID     int64
	Requester    string
	Excerpt      string
	Status       RequestFollowupStatus
	StatusAt     time.Time
	AnnouncedFor time.Duration
	PostedAt     time.Time
	ThreadOpen   bool
	Withdrawn    bool
	Replied      bool
}
