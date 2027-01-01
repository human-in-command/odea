package domain

import "time"

type RecordedActivity struct {
	Since    time.Time
	Until    time.Time
	Agents   []RecordedAgent
	Sessions []RecordedSession
	Threads  []RecordedThread
	Gestures []RecordedGesture
	Requests []RecordedRequest
}
