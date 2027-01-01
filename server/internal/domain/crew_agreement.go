package domain

import (
	"bytes"
	"time"
)

type CrewAgreement struct {
	NeededAgreement
	ID                int64
	Follows           int64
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

func (agreement CrewAgreement) WithoutRequest() CrewAgreement {
	if agreement.State != CrewAgreementPending && agreement.State != CrewAgreementAccepted {
		agreement.Request = ""
	}
	return agreement
}

func (agreement CrewAgreement) IsSameAs(other CrewAgreement) bool {
	mine, err := ReadKeptGesture(agreement.Request)
	if err != nil {
		return false
	}
	theirs, err := ReadKeptGesture(other.Request)
	return err == nil && agreement.Asker.Lineage == other.Asker.Lineage && mine.Call == theirs.Call && bytes.Equal(mine.Input, theirs.Input)
}
