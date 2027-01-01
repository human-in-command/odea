package domain

import (
	"time"

	"odea/shared/apiv3"
)

type AutoAnswerSend struct {
	Content   string
	Result    string
	Option    int
	PlannedAt time.Time
	Now       time.Time
	EventData []byte
}

type AutoAnswerSent struct {
	RequestID       int64
	ThreadID        int64
	ReplyMessageID  int64
	Content         string
	AuthorSessionID *int64
}

type AutoAnswerRecord struct {
	Status          apiv3.AutoAnswerStatus
	Option          int
	AnswerMessageID int64
	SentAt          time.Time
	AuthorSessionID *int64
}

type CitedMessage struct {
	ThreadID  int64
	Automatic bool
}

type (
	AutoAnswerStatus          = apiv3.AutoAnswerStatus
	AutoAnswerThreshold       = apiv3.AutoAnswerThreshold
	AutoAnswerFigures         = apiv3.AutoAnswerFigures
	AutoAnswerCorrectionFacts = apiv3.AutoAnswerCorrectionFacts
)
