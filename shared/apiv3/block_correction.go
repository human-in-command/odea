package apiv3

type BlockCorrection struct {
	Caption     *string `json:"caption"`
	Content     *string `json:"content"`
	FromVersion int     `json:"from_version"`
	Rewritten   bool    `json:"rewritten"`
}
