package handoff

type handoffNoteBody struct {
	_    struct{} `api:"name=HandoffNoteBody"`
	Note string   `json:"note" api:"required,max=200000"`
}

type handoffBody struct {
	_              struct{} `api:"name=HandoffIn,nullable,optional"`
	Reason         string   `json:"reason" api:"hidden"`
	DelayMinutes   int      `json:"delay_minutes" api:"hidden"`
	Tool           string   `json:"tool" api:"null,max=40"`
	Model          string   `json:"model" api:"null,max=100"`
	Reasoning      string   `json:"reasoning" api:"null,max=40"`
	Effort         string   `json:"effort" api:"hidden"`
	Level          string   `json:"level" api:"hidden"`
	PromptCacheTTL string   `json:"prompt_cache_ttl" api:"null,max=10"`
	Confirm        bool     `json:"confirm" api:"default=false"`
	// Approves an explicit launch or handoff on a subscription exhausted or paused for quota (refused with 409 account_exhausted otherwise). Separate from confirm.
	ConfirmExhausted bool   `json:"confirm_exhausted" api:"default=false"`
	HandoffNote      string `json:"handoff_note" api:"hidden"`
	TriggerKind      string `json:"trigger_kind" api:"hidden"`
	ApprovedBy       int64  `json:"approved_by" api:"hidden"`
	// The successor's subscription, by id. Left out, Odea picks it, and a session on an API-key subscription stays on it.
	ToolAccountID *int64 `json:"tool_account_id" api:"null"`
}

type uiHandoffBody struct {
	_                struct{} `api:"name=UiHandoffBody,nullable"`
	Reason           string   `json:"reason" api:"hidden"`
	DelayMinutes     int      `json:"delay_minutes" api:"hidden"`
	Tool             string   `json:"tool" api:"null,max=40"`
	Model            string   `json:"model" api:"null,max=100"`
	Reasoning        string   `json:"reasoning" api:"null,max=40"`
	Level            string   `json:"level" api:"hidden"`
	PromptCacheTTL   string   `json:"prompt_cache_ttl" api:"null,max=10"`
	Confirm          bool     `json:"confirm" api:"hidden"`
	ConfirmExhausted bool     `json:"confirm_exhausted" api:"default=false"`
	HandoffNote      string   `json:"handoff_note" api:"hidden"`
	TriggerKind      string   `json:"trigger_kind" api:"hidden"`
	ApprovedBy       int64    `json:"approved_by" api:"hidden"`
	ToolAccountID    *int64   `json:"tool_account_id" api:"null"`
}
