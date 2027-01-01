package ui

import (
	"encoding/json"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/shared/apiv3"
)

type presetPatchBody struct {
	_       struct{} `api:"name=PresetPatchBody"`
	Title   *string  `json:"title" api:"max=100,min=1"`
	Content *string  `json:"content" api:"min=1"`
	Place   *string  `json:"place" api:"enum=thread|for_you|both"`
}

type nameBody struct {
	_    struct{} `api:"name=NameBody"`
	Name string   `json:"name" api:"required,max=200"`
}

type mergeMachineBody struct {
	_      struct{} `api:"name=MergeMachineBody"`
	IntoID int64    `json:"into_id" api:"required,min=1"`
	Reason string   `json:"reason" api:"max=300,default="`
}

type reasonBody struct {
	_      struct{} `api:"name=ReasonBody,open"`
	Reason string   `json:"reason" api:"required,max=300,min=1"`
}

type presetBody struct {
	_       struct{} `api:"name=PresetBody"`
	Title   string   `json:"title" api:"required,max=100,min=1"`
	Content string   `json:"content" api:"required,min=1"`
	Place   string   `json:"place" api:"enum=thread|for_you|both,default=thread"`
}

type closeThreadBody struct {
	_          struct{} `api:"name=CloseThreadBody"`
	Conclusion string   `json:"conclusion" api:"null"`
	Confirm    bool     `json:"confirm" api:"default=false"`
}

type goalThreadBody struct {
	_    struct{} `api:"name=GoalThreadBody"`
	Goal string   `json:"goal" api:"required,max=300,min=1"`
}

type renameThreadBody struct {
	_       struct{} `api:"name=RenameThreadBody"`
	Subject string   `json:"subject" api:"required"`
}

type reopenThreadBody struct {
	_      struct{} `api:"name=ReopenThreadBody"`
	Reason string   `json:"reason" api:"null"`
}

type closeActionBody struct {
	_     struct{} `api:"name=UiClotureActionBody"`
	State string   `json:"state" api:"required,pattern=^(done|cancelled)$"`
}

type answerBody struct {
	_         struct{} `api:"name=AnswerBody"`
	RequestID int64    `json:"request_id" api:"required"`
	Options   []int    `json:"options" api:"null"`
	Body      *string  `json:"body"`
}

type availabilityBody struct {
	_         struct{}        `api:"name=AvailabilityBody"`
	Agent     string          `json:"agent" api:"required,max=130"`
	TeamID    int64           `json:"team_id" api:"required"`
	Direction string          `json:"direction" api:"enum=listen|open|both,default=listen"`
	ExpiresAt *string         `json:"expires_at" api:"max=40"`
	Liaison   string          `json:"liaison" api:"enum=launch|designate,default=launch"`
	Session   json.RawMessage `json:"session" api:"null,type=string,max=60"`
	Model     *string         `json:"model" api:"max=100"`
}

type forgeAliasBody struct {
	_             struct{} `api:"name=ForgeAliasIn"`
	AliasHost     string   `json:"alias_host" api:"required,max=255,min=1"`
	CanonicalHost string   `json:"canonical_host" api:"required,max=255,min=1"`
}

type installationInstallationBody struct {
	_       struct{} `api:"name=agora__v3__installation__InstallationIn,title=InstallationIn"`
	Machine string   `json:"machine" api:"null,max=63,min=1"`
}

type acceptBody struct {
	_             struct{} `api:"name=AcceptBody"`
	Code          string   `json:"code" api:"required,max=40"`
	AsCurrentUser bool     `json:"as_current_user" api:"default=false"`
	Login         *string  `json:"login" api:"max=63"`
	DisplayName   *string  `json:"display_name" api:"max=200"`
	Email         *string  `json:"email" api:"hidden"`
	PersonalCode  *string  `json:"personal_code" api:"max=160"`
}

type peopleCodeBody struct {
	_    struct{} `api:"name=agora__v3__people__CodeBody,title=CodeBody"`
	Code string   `json:"code" api:"required,max=40"`
}

type uiRejectJoinBody struct {
	_      struct{} `api:"name=UiRejectJoinBody"`
	Reason string   `json:"reason" api:"null,max=200"`
}

type choiceBody struct {
	_             struct{} `api:"name=ChoiceIn"`
	MachineID     int64    `json:"machine_id" api:"required,min=1"`
	Kind          string   `json:"kind" api:"required,enum=tool|root|tool_account|repository|trusted_root|global_mcp"`
	State         string   `json:"state" api:"required,enum=confirmed|excluded|removed"`
	Key           string   `json:"key" api:"null,max=1024,min=1"`
	ToolAccountID *int64   `json:"tool_account_id"`
	Confirm       bool     `json:"confirm"`
}

type removeChoiceBody struct {
	_         struct{} `api:"name=RemoveChoiceIn"`
	MachineID int64    `json:"machine_id" api:"required,min=1"`
	Key       string   `json:"key" api:"required,max=1024,min=1"`
	Confirm   bool     `json:"confirm"`
}

type ignoreRepositoryBody struct {
	_         struct{} `api:"name=IgnoreRepositoryIn"`
	MachineID int64    `json:"machine_id" api:"required,min=1"`
	Key       string   `json:"key" api:"required,max=1024,min=1"`
	Ignored   *bool    `json:"ignored" api:"nonnull,default=true"`
}

type giveLaunchConsentBody struct {
	_    struct{} `api:"inline"`
	Tool string   `json:"tool" api:"required,title=-"`
}

type orgMemberRoleBody struct {
	_    struct{} `api:"name=OrgMemberRoleBody"`
	Role string   `json:"role" api:"required,enum=owner|admin|member|guest"`
}

type invitationBody struct {
	_      struct{} `api:"name=InvitationBody"`
	Role   string   `json:"role" api:"enum=owner|admin|member|guest,default=member"`
	TeamID *int64   `json:"team_id"`
	Label  *string  `json:"label" api:"max=200"`
	Email  *string  `json:"email" api:"max=300"`
}

type decidePendingInviteBody struct {
	Action    string `json:"action"`
	Direction string `json:"direction"`
}

type uiQuestionCloseBody struct {
	_       struct{} `api:"name=UiQuestionCloseBody,nullable"`
	Comment string   `json:"comment" api:"null,max=200"`
}

type startBody struct {
	_         struct{}        `api:"name=StartIn"`
	Card      json.RawMessage `json:"card" api:"required,type=integer"`
	MachineID *int64          `json:"machine_id" api:"hidden"`
	Tool      string          `json:"tool" api:"hidden"`
}

type codeBody struct {
	_    struct{} `api:"name=CodeIn"`
	Code string   `json:"code" api:"required,max=4096"`
}

type remindQuestionBody struct {
	_         struct{} `api:"inline"`
	RequestID int64    `json:"request_id" api:"required,title=-"`
	Delay     string   `json:"delay" api:"required,enum=1h|1d|1w,title=-"`
}

type uiHandoffBatchBody struct {
	_        struct{} `api:"name=UiHandoffBatchBody"`
	Sessions []int64  `json:"sessions" api:"required,min=1"`
}

type uiTerminateBatchBody struct {
	_                struct{} `api:"name=UiTerminateBatchBody"`
	Sessions         []int64  `json:"sessions" api:"required,max=50,min=1"`
	Comment          string   `json:"comment" api:"null"`
	ExpectHibernated []int64  `json:"expect_hibernated"`
}

type requestCompactBody struct {
	ThreadID *int64 `json:"thread_id"`
	Reason   string `json:"reason"`
}

type uiEffortBody struct {
	_         struct{} `api:"name=UiEffortBody"`
	Reasoning string   `json:"reasoning" api:"required,max=40,min=1"`
}

type uiRoleBody struct {
	_    struct{} `api:"name=UiRoleBody"`
	Role string   `json:"role" api:"required,max=60,min=1"`
}

type peopleLoginBody struct {
	_     struct{} `api:"name=agora__v3__people__LoginBody,title=LoginBody"`
	Login string   `json:"login" api:"required,max=63"`
}

type frontBatchBody struct {
	_      struct{}                     `api:"name=FrontBatchIn"`
	Events []map[string]json.RawMessage `json:"events" api:"type=any"`
}

type uiLaunchBody struct {
	_             struct{} `api:"name=UiLaunchBody"`
	Machine       string   `json:"machine" api:"required,max=63,min=1"`
	Tool          string   `json:"tool" api:"required,max=40,min=1"`
	Repository    string   `json:"repository" api:"null,max=100"`
	Folder        string   `json:"folder" api:"null,max=1024"`
	Role          string   `json:"role" api:"required,max=60,min=1"`
	Brief         string   `json:"brief" api:"null"`
	Model         string   `json:"model" api:"null,max=100"`
	Level         string   `json:"level" api:"null,max=20"`
	ToolAccountID *int64   `json:"tool_account_id" api:"null"`
	Reasoning     string   `json:"reasoning" api:"null,max=40"`
	Isolation     string   `json:"isolation" api:"null,max=20"`
	// Approves the launch on an exhausted or quota-paused subscription; otherwise 409
	// account_exhausted (#912).

	// Approves an explicit launch or handoff on a subscription exhausted or paused for quota (refused with 409 account_exhausted otherwise). Separate from confirm.
	ConfirmExhausted bool `json:"confirm_exhausted" api:"default=false"`
	// ConfirmRunning approves the launch while a chain of this requester is
	// still alive for the same thread and role (#1007 C).
	ConfirmRunning bool `json:"confirm_running" api:"default=false"`
}

type previewBody struct {
	_             struct{} `api:"name=PreviewBody"`
	In            string   `json:"in" api:"null,max=40"`
	To            string   `json:"to" api:"null,max=40"`
	At            string   `json:"at" api:"null,max=40"`
	Every         string   `json:"every" api:"null,max=80"`
	EveryInterval string   `json:"every_interval" api:"null,max=40"`
	Until         string   `json:"until" api:"null,max=40"`
	Times         *int     `json:"times" api:"max=10000.0,min=1.0"`
}

type createToolAccountBody struct {
	_        struct{}    `api:"name=CreateToolAccountIn"`
	Provider string      `json:"provider" api:"required,max=40,min=1"`
	Label    string      `json:"label" api:"required,max=100,min=1"`
	APIKey   apiKeyField `json:"api_key" api:"required,writeonly,max=4096,min=8"`
}

type storeCredentialBody struct {
	_      struct{}    `api:"name=StoreCredentialIn"`
	APIKey apiKeyField `json:"api_key" api:"required,writeonly,max=4096,min=8"`
}

type attachBody struct {
	_  struct{} `api:"name=AttachIn"`
	To int64    `json:"to" api:"required"`
}

type detachBody struct {
	_       struct{} `api:"name=DetachIn"`
	Machine string   `json:"machine" api:"required,max=63,min=1"`
}

type subscriptionModeBody struct {
	_    struct{}               `api:"name=SubscriptionModeIn"`
	Mode apiv3.SubscriptionMode `json:"mode" api:"required"`
}

type accountMarksBody struct {
	_          struct{} `api:"name=AccountMarksIn"`
	ZDR        *string  `json:"zdr" api:"nonnull,enum=yes|no"`
	Supervised *bool    `json:"supervised" api:"nonnull"`
}

type setToolAccountPreferredToolBody struct {
	PreferredTool string `json:"preferred_tool"`
}

type promptCacheTTLBody struct {
	_              struct{} `api:"name=PromptCacheTTLIn"`
	PromptCacheTTL *string  `json:"prompt_cache_ttl" api:"null,max=10"`
}

type keyTermsBody struct {
	_            struct{}            `api:"name=KeyTermsIn"`
	UnusedCredit *apiv3.UnusedCredit `json:"unused_credit" api:"required,null"`
	AtZero       *apiv3.AtZero       `json:"at_zero" api:"required,null"`

	CreditPerMonthUSD httpx.OptionalNull[float64] `json:"credit_per_month_usd" api:"null"`
	CreditRenewsOn    httpx.OptionalNull[string]  `json:"credit_renews_on" api:"null,max=10"`
}

type displayBody struct {
	_       struct{} `api:"name=DisplayBody"`
	Display string   `json:"display" api:"type=any"`
}

type launchesElsewhereBody struct {
	_                 struct{} `api:"name=LaunchesElsewhereIn"`
	LaunchesElsewhere *bool    `json:"launches_elsewhere" api:"required,nonnull"`
}

type uiColorBody struct {
	_     struct{} `api:"name=UiColorBody"`
	Repo  string   `json:"repo" api:"required,max=100,min=1"`
	Slot  *int     `json:"slot" api:"max=19.0,min=0.0"`
	Color *string  `json:"color" api:"pattern=^#[0-9a-fA-F]{6}$"`
}

type uiAccessBody struct {
	_      struct{} `api:"name=UiAccessBody"`
	Access string   `json:"access" api:"required,max=40"`
}

type markBody struct {
	_    struct{} `api:"name=MarkBody"`
	Kind string   `json:"kind" api:"type=any"`
	Note *string  `json:"note" api:"nonnull,type=any"`
}

type createDecisionDelegationBody struct {
	_          struct{} `api:"name=CreateDecisionDelegationIn"`
	Agent      string   `json:"agent" api:"required,max=130,min=1"`
	Kind       string   `json:"kind" api:"required,enum=accept_free_tool"`
	MachineIDs []int64  `json:"machine_ids" api:"required,min=1"`
	ExpiresAt  string   `json:"expires_at" api:"required,max=40,min=1"`
}

type updateDecisionDelegationBody struct {
	_          struct{} `api:"name=UpdateDecisionDelegationIn"`
	MachineIDs *[]int64 `json:"machine_ids"`
	ExpiresAt  *string  `json:"expires_at" api:"max=40"`
}

type acceptFreeToolBody struct {
	_       struct{} `api:"name=AcceptFreeToolIn"`
	Machine string   `json:"machine,omitempty" api:"null,max=63"`
	Tool    string   `json:"tool" api:"required,max=40,min=1"`
}
