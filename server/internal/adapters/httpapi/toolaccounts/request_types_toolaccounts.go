package toolaccounts

type machineChoicesBody struct {
	_            struct{}          `api:"name=MachineChoiceIn"`
	Tools        map[string]string `json:"tools" api:"items=@machineChoice"`
	Roots        map[string]string `json:"roots" api:"items=@machineChoice"`
	ToolAccounts map[string]string `json:"tool_accounts" api:"items=@machineChoice"`
	Repositories map[string]string `json:"repositories" api:"items=@machineChoice"`
	TrustedRoots map[string]string `json:"trusted_roots" api:"items=@machineChoice"`
}

type rotationBody struct {
	Force bool `json:"force"`
}

type hiddenNewerModelBody struct {
	Tool     string `json:"tool" api:"required"`
	Provider string `json:"provider" api:"required"`
	Rank     int    `json:"rank" api:"required,enum=10|20|30|40"`
	Model    string `json:"model" api:"required"`
}

type levelChoicesBody struct {
	_ struct{} `api:"inline"`
	// One item per (tool, provider, level) to set.
	Choices []struct {
		Tool string `json:"tool" api:"required"`
		// The subscription's provider; "" applies to every provider of the tool.
		Provider string `json:"provider"`
		// One independent quota of the provider; absent or "" covers the whole provider and drops its per-quota choices of the level (#2740).
		QuotaKey string `json:"quota_key" api:"max=40"`
		Rank     int    `json:"rank" api:"required,enum=10|20|30|40|50"`
		// An id chooses that model for the level, "" means "no model at this level", null restores Odea's default.
		ModelID *string `json:"model_id" api:"required"`
	} `json:"choices"`
}
