package content

import "encoding/json"

type addBlockBody struct {
	_           struct{}          `api:"name=agora__v3__decks__AddBody,title=AddBody"`
	Type        string            `json:"type" api:"default=text"`
	Content     string            `json:"content" api:"null"`
	Attachment  *int64            `json:"attachment" api:"min=1.0"`
	Caption     string            `json:"caption" api:"null"`
	Choices     []json.RawMessage `json:"choices" api:"null,items=@choiceBody"`
	Recommended *int              `json:"recommended" api:"hidden"`
	Beside      bool              `json:"beside" api:"default=false"`
	Panel       *int64            `json:"panel" api:"min=1.0"`
	After       *int64            `json:"after" api:"min=0.0"`
	Confirm     bool              `json:"confirm" api:"default=false"`
	ToWrite     bool              `json:"to_write" api:"default=false"`
	Keep        bool              `json:"keep" api:"default=false"`
}

type panelClaimBody struct {
	_       struct{} `api:"name=PanelClaimBody"`
	Confirm bool     `json:"confirm" api:"default=false"`
}

type blockStatusBody struct {
	_       struct{} `apiui:"name=agora__v3__decks__StatusBody,title=StatusBody"`
	Status  *string  `json:"status" apiui:"required,nonnull"`
	Version int      `json:"version" apiui:"required,min=1.0"`
}

type blockFavoriteBody struct {
	Favorite bool `json:"favorite" api:"required"`
}

type archiveBody struct {
	Version int `json:"version" api:"required,min=1.0"`
}

type proposeBody struct {
	Operation   string  `json:"operation" api:"hidden"`
	Content     *string `json:"content"`
	Caption     *string `json:"caption"`
	Archive     bool    `json:"archive" api:"default=false"`
	Reason      *string `json:"reason"`
	VersionBase int     `json:"version_base" api:"hidden"`
	Version     int     `json:"version" api:"required,min=1.0"`
}

type uiProposeBody struct {
	Content *string `json:"content"`
	Caption *string `json:"caption"`
	Archive bool    `json:"archive" api:"default=false"`
	Reason  *string `json:"reason"`
	Version int     `json:"version" api:"required,min=1.0"`
}

type rejectBody struct {
	_      struct{} `api:"nullable"`
	Reason *string  `json:"reason"`
}
