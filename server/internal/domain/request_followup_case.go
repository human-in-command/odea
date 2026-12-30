package domain

import "time"

type RequestFollowupCase struct {
	Request    RequestFollowupRequest
	Holder     RequestFollowupSession
	Successor  *RequestFollowupSession
	RemindedTo []string
	Now        time.Time
	ReleasedAt time.Time
}
