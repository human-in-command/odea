package apiv3

type DeckReaderSummary struct {
	State     DeckReaderState `json:"state"`
	Remaining int             `json:"remaining"`
	Unread    bool            `json:"unread"`
	Answered  bool            `json:"answered"`
}
