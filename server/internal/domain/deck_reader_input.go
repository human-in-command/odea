package domain

import "time"

type DeckReaderInput struct {
	State           DeckState
	Round           int
	Audience        string
	Archived        bool
	AnsweredRound   *int
	ReadyAt         *time.Time
	ReviewedAt      *time.Time
	OpenedAt        *time.Time
	FiledAt         *time.Time
	FiledComment    DeckInboxComment
	DismissedAt     *time.Time
	ThreadsClosedAt *time.Time
	News            bool
	Panels          []Block
}
