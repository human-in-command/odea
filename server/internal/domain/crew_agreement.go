package domain

import "time"

type CrewAgreement struct {
	NeededAgreement
	ID                int64
	AskerSession      int64
	Request           string
	State             CrewAgreementState
	AnswerReason      string
	AnsweredBySession int64
	AnsweredByUser    int64
	Made              MadeGesture
	CreatedAt         time.Time
	AnsweredAt        time.Time
}
