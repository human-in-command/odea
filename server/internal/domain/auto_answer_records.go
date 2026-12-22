package domain

import (
	"time"

	"odea/shared/apiv3"
)

// AutoAnswerSend is what the rule hands to storage to send one automatic answer.
type AutoAnswerSend struct {
	Content   string
	Result    string
	Option    int
	PlannedAt time.Time
	Now       time.Time
	EventData []byte
}

// AutoAnswerSent is an automatic answer that left.
type AutoAnswerSent struct {
	RequestID       int64
	ThreadID        int64
	ReplyMessageID  int64
	Content         string
	AuthorSessionID *int64
}

// AutoAnswerRecord is the automatic answer of a card, as a correction reads it.
type AutoAnswerRecord struct {
	Status          apiv3.AutoAnswerStatus
	Option          int
	AnswerMessageID int64
	SentAt          time.Time
	AuthorSessionID *int64
}

// CitedMessage is what a decision reads of the message it cites.
type CitedMessage struct {
	ThreadID  int64
	Automatic bool
}

// The wire shapes of the automatic answer that storage reads and writes.
type (
	AutoAnswerStatus          = apiv3.AutoAnswerStatus
	AutoAnswerThreshold       = apiv3.AutoAnswerThreshold
	AutoAnswerFigures         = apiv3.AutoAnswerFigures
	AutoAnswerCorrectionFacts = apiv3.AutoAnswerCorrectionFacts
)
