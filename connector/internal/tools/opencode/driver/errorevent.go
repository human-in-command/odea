package driver

import "time"

type ErrorEvent struct {
	Message    string
	Status     int
	RetryAfter time.Duration
}
