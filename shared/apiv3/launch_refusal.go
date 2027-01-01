package apiv3

// LaunchRefusalDetails are the facts a refused launch carries under "details".
// Each refusal sets its own fields: an unset one is absent, a set one is written
// even when empty. "details" stays open: other refusals have their own keys.
type LaunchRefusalDetails struct {
	AccountID       *int64   `json:"account_id,omitempty"`
	AvailableModels []string `json:"available_models,omitempty"`
	Key             *string  `json:"key,omitempty"`
	Label           *string  `json:"label,omitempty"`
	Machine         *string  `json:"machine,omitempty"`
	MachineID       *int64   `json:"machine_id,omitempty"`
	Path            *string  `json:"path,omitempty"`
	Provider        *string  `json:"provider,omitempty"`
	ReasonCode      *string  `json:"reason_code,omitempty"`
	Repository      *string  `json:"repository,omitempty"`
	ResetsAt        *string  `json:"resets_at,omitempty"`
	Tool            *string  `json:"tool,omitempty"`
	Window          *string  `json:"window,omitempty"`
	ToolVersion     *string  `json:"tool_version,omitempty"`
	TestedMin       *string  `json:"tested_min,omitempty"`
	TestedMax       *string  `json:"tested_max,omitempty"`
}
