package domain

import (
	"time"

	"odea/shared/apiv3"
)

type DeckReaderState = apiv3.DeckReaderState

const (
	DeckReaderFiled    = apiv3.DeckReaderFiled
	DeckReaderAnswered = apiv3.DeckReaderAnswered
	DeckReaderToAnswer = apiv3.DeckReaderToAnswer
	DeckReaderToRead   = apiv3.DeckReaderToRead
)

const deckAutoFileAfter = 3 * 24 * time.Hour

func DeckReaderOf(input DeckReaderInput, now time.Time) DeckReader {
	asks := input.Audience != "agents" && DeckDecisions(input.Panels) > 0
	switch {
	case IsDeckFiledAutomatically(input.Audience, input.ThreadsClosedAt, input.DismissedAt, now) || deckStaysFiled(input, asks):
		return DeckReader{State: DeckReaderFiled}
	case DeckAnswered(string(input.State), input.Round, input.AnsweredRound):
		return DeckReader{State: DeckReaderAnswered}
	}
	unread := input.OpenedAt == nil || (input.ReadyAt != nil && input.OpenedAt.Before(*input.ReadyAt))
	if asks && !input.Archived && (deckStillOpen(input) || deckTakenOutSinceClosed(input)) {
		return DeckReader{State: DeckReaderToAnswer, Remaining: OpenChoices(input.Panels), Unread: unread}
	}
	return DeckReader{State: DeckReaderToRead, Unread: unread}
}

func IsDeckFiledAutomatically(audience string, threadsClosedAt, dismissedAt *time.Time, now time.Time) bool {
	if audience != "human" || threadsClosedAt == nil || threadsClosedAt.After(now.Add(-deckAutoFileAfter)) {
		return false
	}
	return dismissedAt == nil || dismissedAt.Before(*threadsClosedAt)
}

func deckStaysFiled(input DeckReaderInput, asks bool) bool {
	if input.FiledAt == nil || (input.News && !asks) {
		return false
	}
	return input.State != DeckStateReady || input.ReadyAt == nil || !input.ReadyAt.After(*input.FiledAt)
}

func deckStillOpen(input DeckReaderInput) bool {
	return input.State == DeckStateReady || (input.State == DeckStateDraft && input.Round > 1)
}

func deckTakenOutSinceClosed(input DeckReaderInput) bool {
	if input.State != DeckStateReviewed || input.FiledAt != nil || input.DismissedAt == nil {
		return false
	}
	return input.ReviewedAt == nil || !input.DismissedAt.Before(*input.ReviewedAt)
}
