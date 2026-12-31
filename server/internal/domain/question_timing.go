package domain

import "time"

type QuestionTiming struct {
	Urgency   QuestionUrgency
	ExpiresIn time.Duration
	Timed     bool
}
