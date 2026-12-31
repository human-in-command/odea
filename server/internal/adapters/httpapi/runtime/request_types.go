package runtime

import "encoding/json"

type deliverTaskBody struct {
	_ struct{} `api:"name=SessionDeliverIn,open"`
	// Optional target thread ID; defaults to the session's spawn target thread.
	ThreadID int64 `json:"thread_id" api:"title=-"`
	// Structured JSON object validated against the session's task_contract.output_schema. Mutually exclusive with blocked.
	Output json.RawMessage `json:"output" api:"type=object,title=-"`
	// Explicit blockage reason or question when the worker cannot fulfill the contract. Mutually exclusive with output.
	Blocked string `json:"blocked" api:"title=-"`
	// Optional one-line summary for the posted thread message.
	Summary string `json:"summary" api:"max=200,title=-"`
}

type reconnectStepBody struct {
	_            struct{} `api:"name=HandedBackIn,open"`
	Step         string   `json:"step" api:"required,enum=link|done|failed"`
	URL          string   `json:"url" api:"null,max=4096"`
	UserCode     string   `json:"user_code" api:"null,max=32"`
	AwaitingCode *bool    `json:"awaiting_code" api:"nonnull,default=false"`
	Message      string   `json:"message" api:"null,max=300"`
}

type acksBody struct {
	_    struct{}  `api:"name=AcksIn"`
	Acks []ackBody `json:"acks" api:"required,max=500"`
}

type ackBody struct {
	_         struct{} `api:"name=AckIn"`
	SessionID int64    `json:"session_id" api:"required"`
	UpTo      string   `json:"up_to" api:"required,max=40,min=3"`
}

type claimDeliveryBody struct {
	_         struct{} `api:"name=DelivererIn"`
	Deliverer string   `json:"deliverer" api:"required,const=connector"`
}

type pendingBody struct {
	_          struct{} `api:"name=WaitIn"`
	MessageIDs []int64  `json:"message_ids" api:"required,max=20,min=1"`
	Since      string   `json:"since" api:"required,max=40,min=3"`
}

type servedWelcomeBody struct {
	_             struct{} `api:"name=WelcomeServedIn"`
	Tool          string   `json:"tool" api:"required,max=40,min=1"`
	Source        string   `json:"source" api:"required,max=20,min=1"`
	Body          string   `json:"body" api:"required,max=64000"`
	Characters    int      `json:"characters" api:"required,min=0.0"`
	Bytes         int      `json:"bytes" api:"required,min=0.0"`
	MaxCharacters int      `json:"max_characters" api:"min=0.0,default=0"`
	MaxBytes      int      `json:"max_bytes" api:"min=0.0,default=0"`
	Short         bool     `json:"short" api:"default=false"`
}

type connectorWaitBody struct {
	_        struct{}          `api:"name=StreamIn"`
	Wait     *float64          `json:"wait" api:"nonnull,min=0.0,default=25"`
	TimeoutS *float64          `json:"timeout_s" api:"hidden"`
	Limit    int               `json:"limit" api:"null,max=200.0,min=1.0"`
	Sessions []waitSessionBody `json:"sessions" api:"max=200"`
}

type waitSessionBody struct {
	_         struct{} `api:"name=StreamSessionIn"`
	SessionID int64    `json:"session_id" api:"required"`
	After     string   `json:"after" api:"null,max=40"`
	Listening *bool    `json:"listening" api:"nonnull,default=true"`
	State     string   `json:"state" api:"enum=alive_idle|alive_busy,default=alive_idle"`
	Blocked   *string  `json:"blocked" api:"max=200"`
}

type permissionRequestBody struct {
	_              struct{}        `api:"name=PermissionRequestIn"`
	SessionID      int64           `json:"session_id" api:"required"`
	RequestID      string          `json:"request_id" api:"required,max=64"`
	Type           string          `json:"type" api:"null,enum=tool|sandbox|other"`
	Tool           string          `json:"tool" api:"required,max=200"`
	Input          json.RawMessage `json:"input" api:"required,type=string,max=65536"`
	InputTruncated bool            `json:"input_truncated" api:"default=false"`
	InputSHA256    string          `json:"input_sha256" api:"required,max=64"`
	Options        []string        `json:"options" api:"required,max=2"`
	Since          string          `json:"since" api:"required,max=40"`
	ExpiresOn      string          `json:"expires_on" api:"required,max=40"`
}

type permissionAnswerBody struct {
	_           struct{} `api:"name=AnswerIn"`
	Decision    string   `json:"decision" api:"required,enum=allow|deny"`
	Reason      string   `json:"reason" api:"null,max=2000"`
	InputSHA256 string   `json:"input_sha256" api:"required,max=64"`
}

type startReconnectBody struct {
	MachineID int64  `json:"machine_id"`
	ID        string `json:"id"`
	Tool      string `json:"tool"`
}
