package apiv3

type DeckReaderState string

const (
	DeckReaderFiled         DeckReaderState = "filed"
	DeckReaderAnswered      DeckReaderState = "answered"
	DeckReaderToAnswer      DeckReaderState = "to_answer"
	DeckReaderToRead        DeckReaderState = "to_read"
	DeckReaderInPreparation DeckReaderState = "in_preparation"
)

func AllDeckReaderStates() []DeckReaderState {
	return []DeckReaderState{DeckReaderFiled, DeckReaderAnswered, DeckReaderToAnswer, DeckReaderToRead, DeckReaderInPreparation}
}

func (s DeckReaderState) Valid() bool {
	switch s {
	case DeckReaderFiled, DeckReaderAnswered, DeckReaderToAnswer, DeckReaderToRead, DeckReaderInPreparation:
		return true
	default:
		return false
	}
}
