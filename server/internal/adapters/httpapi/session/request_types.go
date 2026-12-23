package session

// The request bodies of this package that the OpenAPI document describes. The
// `api` tags carry what a type does not say; see internal/webcontract.

type detachBody struct {
	_      struct{} `api:"name=DetachBody,nullable,open"`
	Reason string   `json:"reason" api:"null,max=200"`
}

// sessionPatchBody only documents: the handler tells an absent key from a null
// one, so it decodes into a map.
type sessionPatchBody struct {
	Role         string `json:"role" api:"null,max=500"`
	Presence     string `json:"presence" api:"null,enum=available|busy|away"`
	PresenceNote string `json:"presence_note" api:"null,max=500"`
}

var _ = sessionPatchBody{}
