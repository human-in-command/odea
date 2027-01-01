package domain

import (
	"time"
)

const (
	SeatNameMax             = 100
	SeatBriefMax            = 1500
	SeatAnswerWithinDefault = PlanDuration(2 * time.Hour)
)

type Seat struct {
	Key            SeatKey            `json:"key"`
	Name           string             `json:"name"`
	Above          SeatKey            `json:"above,omitempty"`
	Brief          string             `json:"brief,omitempty"`
	Levels         SeatLevels         `json:"levels"`
	HeldBy         PlanCount          `json:"held_by"`
	ReinforceAt    *int               `json:"reinforce_at,omitempty"`
	SessionsUnder  *int               `json:"sessions_under,omitempty"`
	OpensThreads   *SeatThreadOpening `json:"opens_threads,omitempty"`
	QuestionsOwner bool               `json:"questions_owner"`
	AnswerWithin   PlanDuration       `json:"answer_within"`
	SessionsEnd    SeatSessionEnd     `json:"sessions_end"`
}
