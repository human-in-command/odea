package domain

import (
	"time"

	"odea/shared/apiv3"
)

type DeckReaderState = apiv3.DeckReaderState

const (
	DeckReaderFiled         = apiv3.DeckReaderFiled
	DeckReaderAnswered      = apiv3.DeckReaderAnswered
	DeckReaderToAnswer      = apiv3.DeckReaderToAnswer
	DeckReaderToRead        = apiv3.DeckReaderToRead
	DeckReaderInPreparation = apiv3.DeckReaderInPreparation
)

const deckAutoFileAfter = 3 * 24 * time.Hour

func DeckReaderOf(input DeckReaderInput, now time.Time) DeckReader {
	if input.State == DeckStateDraft && input.Round <= 1 && input.Audience != "agents" {
		return DeckReader{
			State: DeckReaderInPreparation,
			Inbox: ForYouItemStateOpen,
		}
	}
	asks := input.Audience != "agents" && DeckDecisions(input.Panels) > 0
	reader := DeckReader{Answered: DeckAnswered(string(input.State), input.Round, input.AnsweredRound)}
	kept := deckStaysFiled(input, asks)
	if kept || IsDeckFiledAutomatically(input.Audience, input.ThreadsClosedAt, input.DismissedAt, now) {
		reader.State, reader.Inbox, reader.Filing = DeckReaderFiled, ForYouItemStateFiled, DeckInboxCommentAutomatic
		if kept {
			reader.Filing = input.FiledComment
		}
		return reader
	}
	unseen := input.OpenedAt == nil || (input.ReadyAt != nil && input.OpenedAt.Before(*input.ReadyAt))
	reader.Inbox = deckInboxStateOf(input, unseen && !reader.Answered)
	if reader.Answered {
		reader.State = DeckReaderAnswered
		return reader
	}
	reader.State, reader.Unread = DeckReaderToRead, unseen
	if asks && !input.Archived && (deckStillOpen(input) || deckTakenOutSinceClosed(input)) {
		reader.State, reader.Remaining = DeckReaderToAnswer, OpenChoices(input.Panels)
	}
	return reader
}

func deckInboxStateOf(input DeckReaderInput, newVersion bool) ForYouItemState {
	switch {
	case input.OpenedAt == nil:
		return ForYouItemStateNew
	case input.News || newVersion:
		return ForYouItemStateModified
	}
	return ForYouItemStateOpen
}

func IsDeckFiledAutomatically(audience string, threadsClosedAt, dismissedAt *time.Time, now time.Time) bool {
	if audience != "human" || threadsClosedAt == nil || threadsClosedAt.After(now.Add(-deckAutoFileAfter)) {
		return false
	}
	return dismissedAt == nil || dismissedAt.Before(*threadsClosedAt)
}

func DeckFiledWithoutPanels(input DeckReaderInput, now time.Time) bool {
	if input.State == DeckStateDraft && input.Round <= 1 && input.Audience != "agents" {
		return false
	}
	if input.FiledAt != nil && input.News {
		return false
	}
	if IsDeckFiledAutomatically(input.Audience, input.ThreadsClosedAt, input.DismissedAt, now) {
		return true
	}
	if input.FiledAt == nil {
		return false
	}
	return input.State != DeckStateReady || input.ReadyAt == nil || !input.ReadyAt.After(*input.FiledAt)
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
