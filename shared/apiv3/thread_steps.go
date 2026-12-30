package apiv3

type ThreadSteps struct {
	HiddenDone int          `json:"hidden_done"`
	Items      []ThreadStep `json:"items"`
	Stale      bool         `json:"stale"`
	UpdatedAt  *string      `json:"updated_at"`
	Version    string       `json:"version"`
	Visible    []ThreadStep `json:"visible"`
}
