package worker

import "time"

type RequestFollowupCandidate struct {
	StatusID          int64
	MessageID         int64
	ThreadID          int64
	PostedAt          time.Time
	ReceivedAt        time.Time
	StartedAt         *time.Time
	ETAMinutes        *int
	HolderReminded    bool
	RequesterReminded bool
	Replied           bool
	Holder            RequestFollowupSessionFacts
	Successor         *RequestFollowupSessionFacts
	Requester         RequestFollowupTarget
}
