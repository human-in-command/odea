package apiv3

type DeckReaderDetail struct {
	DeckReaderSummary
	Unsent bool `json:"unsent"`
}
