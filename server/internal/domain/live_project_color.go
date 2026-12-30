package domain

type LiveProjectColorChanged struct {
	Repo string `json:"repo"`
	Slot int    `json:"slot"`
}
