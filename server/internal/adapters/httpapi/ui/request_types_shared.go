package ui

type eraseBody struct {
	_      struct{} `api:"name=EraseBody"`
	Reason string   `json:"reason" api:"required,max=500"`
}

type messageEraseBody struct {
	_      struct{} `api:"name=MessageEraseBody"`
	Reason string   `json:"reason" api:"required,max=500"`
}

type openToTeamBody struct {
	_       struct{} `api:"name=OpenToTeamBody" apiui:"name=UiOpenToTeamBody"`
	Confirm bool     `json:"confirm" api:"default=false"`
}

// availabilityEditBody and billingTierBody are what a handler reads from a map,
// to tell an absent key from a null one.
type availabilityEditBody struct {
	_         struct{} `api:"name=agora__v3__availability__EditBody,title=EditBody"`
	Direction string   `json:"direction" api:"null,enum=listen|open|both"`
	ExpiresAt string   `json:"expires_at" api:"null,max=40"`
	Liaison   string   `json:"liaison" api:"null,enum=launch|designate"`
	Session   string   `json:"session" api:"null,max=60"`
	Model     string   `json:"model" api:"null,max=100"`
}

type billingTierBody struct {
	_        struct{} `api:"inline"`
	Override string   `json:"billing_tier_override" api:"enum=free|paid,title=-"`
	Tier     string   `json:"billing_tier" api:"hidden"`
}

var (
	_ availabilityEditBody
	_ billingTierBody
)
