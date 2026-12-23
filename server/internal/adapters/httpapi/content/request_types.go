package content

// The request bodies of this package that the OpenAPI document describes. The
// `api` tags carry what a type does not say; see internal/webcontract.

// choiceBody is the documented object form of a choice; domain.DeckChoice reads it.
type choiceBody struct {
	Key    string `json:"key"`
	Label  string `json:"label" api:"required"`
	Resume bool   `json:"resume" api:"default=false"`
}

// anchorBody is the documented form of a remark anchor, kept as sent.
type anchorBody struct {
	Quote  string `json:"quote" api:"required,max=1000,min=1"`
	Before string `json:"before" api:"max=120,default="`
	After  string `json:"after" api:"max=120,default="`
}

// emptyBody describes the routes whose documented body no handler reads.
type emptyBody struct {
	_ struct{} `api:"nullable"`
}

var (
	_ = choiceBody{}
	_ = anchorBody{}
	_ = emptyBody{}
)
