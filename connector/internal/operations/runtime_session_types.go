package operations

// -- session --

type sessionMetricRaw struct {
	State       string `json:"state,omitempty"`
	Reason      string `json:"reason,omitempty"`
	ContextUsed *int64 `json:"context_used,omitempty"`
	Nature      string `json:"nature,omitempty"`
	Model       string `json:"model,omitempty"`
	ContextMax  *int64 `json:"context_max,omitempty"`
	Percent     *int64 `json:"percent,omitempty"`
}
