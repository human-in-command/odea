package domain

type DeckReader struct {
	State     DeckReaderState
	Remaining int
	Unread    bool
}
