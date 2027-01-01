package content

// The api tags carry what a type does not say; see internal/webcontract.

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

type attachmentJSONBody struct {
	_             struct{} `api:"name=AttachmentIn,optional"`
	Name          string   `json:"name"`
	ContentType   string   `json:"content_type"`
	DataBase64    string   `json:"data_base64"`
	ContentBase64 string   `json:"content_base64" api:"hidden"`
	Data          string   `json:"data" api:"hidden"`
	Carrier       *bool    `json:"carrier" api:"null"`
}
