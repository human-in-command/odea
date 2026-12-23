package content

import "encoding/json"

type activateIn struct {
	Code string `json:"code" api:"required,max=80,min=4"`
}

type gatewayAskIn struct {
	Content string            `json:"content" api:"required,max=32000,min=1"`
	Summary string            `json:"summary" api:"max=200"`
	Options []json.RawMessage `json:"options" api:"max=6,items=string,itemmax=200,itemmin=1"`
	// Zero-based index in options, which it requires.
	Recommended *int `json:"recommended" api:"min=0"`
}

type documentIn struct {
	Title   string `json:"title" api:"required,max=400,min=1"`
	Content string `json:"content" api:"required,min=1"`
}

type messageIn struct {
	Content      string `json:"content" api:"required,max=32000,min=1"`
	ReplyTo      *int64 `json:"reply_to"`
	ReplyToAlias *int64 `json:"reponse_a" api:"hidden"`
}

type createIn struct {
	Name string `json:"name" api:"required,max=40,min=2"`
	// Lifetime in hours. Omitted, null, 0 or less gives the default.
	DurationH   int    `json:"duration_h" api:"null,max=8760,default=24"`
	History     *bool  `json:"history" api:"nonnull,default=true"`
	Permissions string `json:"permissions" api:"enum=read_write|read_only|write_only|read_ask,default=read_write"`
	Mode        string `json:"mode" api:"hidden"`
}

// extendIn and rearmIn share one documented body.
type extendIn struct {
	_             struct{} `api:"name=RearmIn"`
	DurationHours int      `json:"duration_h" api:"null"`
}

type rearmIn struct {
	DurationHours int   `json:"duration_h" api:"null"`
	History       *bool `json:"history" api:"hidden"`
}
