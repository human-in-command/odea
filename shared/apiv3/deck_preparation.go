package apiv3

// DeckPreparation summarizes the writing progress of a document whose version is in draft.
type DeckPreparation struct {
	Version       int `json:"version"`
	WrittenPanels int `json:"written_panels"`
	TotalPanels   int `json:"total_panels"`
	Agents        int `json:"agents"`
}
