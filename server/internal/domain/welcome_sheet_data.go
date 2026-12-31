package domain

import (
	"time"

	"odea/shared/apiv3"
)

// Welcome sheet payload types alias shared/apiv3 definitions so domain,
// httpapi, and connector share a single schema.

type (
	WelcomeIdentity       = apiv3.WelcomeIdentity
	WelcomeSessionInfo    = apiv3.WelcomeSessionInfo
	WelcomeBirthThread    = apiv3.WelcomeBirthThread
	WelcomeBirth          = apiv3.WelcomeBirth
	WelcomeInvitation     = apiv3.WelcomeInvitation
	WelcomeMandate        = apiv3.WelcomeMandate
	WelcomeFreshThread    = apiv3.WelcomeFreshThread
	WelcomeCompactThread  = apiv3.WelcomeCompactThread
	WelcomeThreads        = apiv3.WelcomeThreads
	WelcomeRequestThread  = apiv3.WelcomeRequestThread
	WelcomeRequestItem    = apiv3.WelcomeRequestItem
	WelcomeRequests       = apiv3.WelcomeRequests
	WelcomeBreadcrumbItem = apiv3.WelcomeBreadcrumbItem
	WelcomeBreadcrumbs    = apiv3.WelcomeBreadcrumbs
	WelcomeStaleItem      = apiv3.WelcomeStaleItem
	WelcomeGapItem        = apiv3.WelcomeGapItem
	WelcomeGaps           = apiv3.WelcomeGaps
	WelcomeRepoQuestion   = apiv3.WelcomeRepoQuestion
	WelcomeRepository     = apiv3.WelcomeRepository
	WelcomeWaiting        = apiv3.WelcomeWaiting
	WelcomeAskHuman       = apiv3.WelcomeAskHuman
)

// WelcomeData is the full structured welcome sheet payload passed to RenderWelcomeSheet
// and returned by ?format=json.
type WelcomeData struct {
	// Location is the instance time zone of the displayed times (nil: UTC).
	Location *time.Location `json:"-"`

	Lang                  string              `json:"lang"`
	Identity              WelcomeIdentity     `json:"identity"`
	Session               WelcomeSessionInfo  `json:"session"`
	Birth                 WelcomeBirth        `json:"birth"`
	Invitations           []WelcomeInvitation `json:"invitations"`
	Threads               WelcomeThreads      `json:"threads"`
	Requests              WelcomeRequests     `json:"requests"`
	Breadcrumbs           WelcomeBreadcrumbs  `json:"breadcrumbs"`
	Stale                 []WelcomeStaleItem  `json:"stale"`
	Gaps                  WelcomeGaps         `json:"gaps"`
	Repository            *WelcomeRepository  `json:"repository"`
	SharedExternalThreads []int64             `json:"shared_external_threads"`
	ClientZDRThreads      []int64             `json:"client_zdr_threads"`
	Rules                 []string            `json:"rules"`
	BaseRules             []string            `json:"base_rules"`
	Commands              string              `json:"commands"`
	Short                 bool                `json:"short"`
	Profile               WelcomeProfile      `json:"profile,omitempty"`
	HasHumanThread        bool                `json:"-"`
	KeptCode              bool                `json:"-"`
	Access                string              `json:"access"` // "api" | "command"
	BaseURL               string              `json:"base_url"`
	InboxPending          int                 `json:"inbox_pending"`
	Waiting               WelcomeWaiting      `json:"waiting"`
	QuestionHuman         WelcomeAskHuman     `json:"question_human"`
	News                  []string            `json:"news"`
	TaskContract          *TaskContract       `json:"task_contract,omitempty"`

	// SecretProtected is true when the session holds a session secret: the API
	// examples then carry its header. The value itself is never in the sheet.
	SecretProtected bool `json:"-"`
}
