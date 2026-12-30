package domain

import "time"

type RequestFollowupSession struct {
	Address           string
	State             RequestFollowupSessionState
	RestSince         time.Time
	HumanCardAnswered bool
}
