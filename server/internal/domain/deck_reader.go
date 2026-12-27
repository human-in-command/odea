package domain

type DeckReader struct {
	State     DeckReaderState
	Remaining int
	Unread    bool
}

func (reader DeckReader) OnEarlierVersion(panels []Block) DeckReader {
	if reader.State == DeckReaderToAnswer {
		reader.Remaining = OpenChoices(panels)
	}
	return reader
}
