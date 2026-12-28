package domain

import "odea/shared/apiv3"

type DeckReader struct {
	State     DeckReaderState
	Answered  bool
	Remaining int
	Unread    bool
	Inbox     ForYouItemState
	Filing    DeckInboxComment
}

func DeckReaderSummaryOf(reader DeckReader) apiv3.DeckReaderSummary {
	return apiv3.DeckReaderSummary{State: reader.State, Remaining: reader.Remaining, Unread: reader.Unread, Answered: reader.Answered}
}

func (reader DeckReader) OnEarlierVersion(panels []Block) DeckReader {
	if reader.State == DeckReaderToAnswer {
		reader.Remaining = OpenChoices(panels)
	}
	return reader
}
