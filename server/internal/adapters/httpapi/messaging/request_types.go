package messaging

import (
	"encoding/json"

	"odea/server/internal/domain"
)

// The api tags carry what a type does not say; see internal/webcontract.

type arianeBody struct {
	To       string `json:"to" api:"required,max=200,min=1"`
	ThreadID int64  `json:"thread_id" api:"required"`
	Line     string `json:"line" api:"required"`
}

type requestRemovalBody struct {
	_      struct{} `api:"name=agora__v3__requests__RemovalBody,title=RemovalBody"`
	Reason string   `json:"reason" api:"required,max=300"`
}

type requestStatusBody struct {
	_          struct{} `api:"name=agora__v3__requests__StatusBody,title=StatusBody"`
	State      string   `json:"state" api:"required,enum=in_progress|done"`
	ETAMinutes *int     `json:"eta_minutes" api:"exclmin=0.0,max=100000.0"`
	Result     string   `json:"result" api:"null,max=300"`
}

// mandateIn is documented on a thread creation and read by nothing.
type mandateIn struct {
	Mode         string `json:"mode" api:"enum=floating|fixed,default=floating"`
	Take         bool   `json:"take" api:"default=false"`
	HumanSpokeAt string `json:"human_spoke_at" api:"null"`
	Line         string `json:"line" api:"null"`
}

var _ = mandateIn{}

type createThreadBody struct {
	_            struct{}          `api:"name=CreateBody"`
	Subject      string            `json:"subject" api:"required"`
	Goal         string            `json:"goal" api:"null,max=300"`
	Participants []string          `json:"participants" api:"max=100"`
	Roles        map[string]string `json:"roles" api:"hidden"`
	Models       map[string]string `json:"models" api:"hidden"`
	Access       string            `json:"access" api:"null,max=40"`
	TeamID       *int64            `json:"team_id"`
	RefersTo     *int64            `json:"refers_to"`
	HumanQuote   string            `json:"human_quote" api:"null,max=1000"`
	DocIDs       []int64           `json:"doc_ids" api:"null"`
	DocReadOnly  bool              `json:"doc_readonly" api:"default=false"`
	ReadOnly     bool              `json:"readonly" api:"hidden"`
	WithoutMe    bool              `json:"without_me" api:"default=false"`
	_            string            `api:"unread,name=type,default=closed,max=40"`
	_            *mandateIn        `api:"unread,name=mandate,title=-"`
}

type uiCreateThreadBody struct {
	_            struct{} `api:"name=UiThreadBody"`
	Subject      string   `json:"subject" api:"required"`
	Goal         string   `json:"goal" api:"null,max=600"`
	Participants []string `json:"participants" api:"max=20"`
	Access       string   `json:"access" api:"null,max=40"`
	TeamID       *int64   `json:"team_id" api:"min=1.0"`
}

type closeThreadBody struct {
	_          struct{} `api:"name=CloseBody,optional"`
	Conclusion string   `json:"conclusion" api:"null"`
	Confirm    bool     `json:"confirm" api:"default=false"`
}

type joinBody struct {
	_ struct{} `api:"nullable,optional"`
	// Why the caller enters. Required from an agent session, never from a person.
	Reason string `json:"reason" api:"null,max=200"`
}

type joinRequestBody struct {
	Reason string `json:"reason" api:"required,max=80,min=1"`
}

type leaveBody struct {
	_       struct{} `api:"name=LeaveBody,nullable" apiui:"name=UiLeaveBody,nullable"`
	Reason  string   `json:"reason" api:"null"`
	Confirm bool     `json:"confirm" api:"default=false"`
}

type mandateBody struct {
	HumanSpokeAt string `json:"human_spoke_at" api:"required"`
	Line         string `json:"line" api:"required"`
}

// The participant of an invitation is the same as its agent: one of the two names
// the newcomer.
type inviteBody struct {
	_           struct{} `api:"name=agora__v3__threads__AddBody,title=AddBody"`
	Agent       string   `json:"agent" api:"required,max=200,min=1"`
	Participant string   `json:"participant" api:"hidden"`
	Address     string   `json:"address" api:"hidden"`
	History     *bool    `json:"history" api:"required,nonnull"`
	// Why the caller brings this participant in. Required from an agent session, never from a person.
	Reason string `json:"reason" api:"null,max=200"`
	_      string `api:"unread,name=role,null,max=60"`
}

type uiInviteBody struct {
	_       struct{} `api:"name=UiInvitationBody"`
	Agent   string   `json:"agent" api:"required,max=200,min=1"`
	History *bool    `json:"history" api:"nonnull,default=true"`
}

type participantRemovalBody struct {
	_           struct{} `api:"name=agora__v3__threads__RemovalBody,title=RemovalBody"`
	Agent       string   `json:"agent" api:"required,max=200,min=1"`
	Participant string   `json:"participant" api:"hidden"`
	Address     string   `json:"address" api:"hidden"`
}

type uiParticipantRemovalBody struct {
	_     struct{} `api:"name=UiRemovalBody"`
	Agent string   `json:"agent" api:"required,max=200,min=1"`
}

type rejectJoinBody struct {
	_      struct{} `api:"optional"`
	Target string   `json:"target" api:"null,max=200"`
	Reason string   `json:"reason" api:"null,max=200"`
}

type reopenBody struct {
	_      struct{} `api:"optional"`
	Reason string   `json:"reason" api:"null"`
}

type wakeupBody struct {
	_             struct{} `api:"name=SetBody"`
	In            string   `json:"in" api:"null,max=40"`
	To            string   `json:"to" api:"null,max=40"`
	At            string   `json:"at" api:"null,max=40"`
	Every         string   `json:"every" api:"null,max=80"`
	EveryInterval string   `json:"every_interval" api:"null,max=40"`
	Until         string   `json:"until" api:"null,max=40"`
	Times         *int     `json:"times" api:"max=10000.0,min=1.0"`
	// Seat keys in the thread's crew to wake; cannot be combined with self.
	Seats []string `json:"seats" api:"null,itemmax=40,itemmin=1"`
	// Wake only the calling session and its handoff lineage; cannot be combined with seats.
	Self bool   `json:"self"`
	Body string `json:"body" api:"required,max=200000"`
}

type accessBody struct {
	Access string `json:"access" api:"required,max=40"`
}

type goalBody struct {
	Goal string `json:"goal" api:"required,max=300,min=1"`
}

type renameBody struct {
	Subject string `json:"subject" api:"required"`
}

type threadStepBody struct {
	ID     *int64                  `json:"id" api:"min=1.0"`
	Body   string                  `json:"body" api:"required,min=1,max=300"`
	Status domain.ThreadStepStatus `json:"status" api:"default=to_discuss"`
}

type replaceThreadStepsBody struct {
	Version string           `json:"version" api:"required,min=1"`
	Steps   []threadStepBody `json:"steps" api:"required,max=20"`
}

// postMessageBody is documented as a free object: none of its fields is in the
// document.
type postMessageBody struct {
	_       struct{}      `api:"inline"`
	Content string        `json:"content"`
	Summary string        `json:"summary"`
	ReplyTo optionalInt64 `json:"reply_to" api:"type=integer,null"`
	Files   []int64       `json:"files"`
	Request *struct {
		Recipients   []string          `json:"recipients"`
		Question     bool              `json:"question"`
		Announcement bool              `json:"announcement"`
		AnswerMode   string            `json:"answer_mode"`
		Urgency      string            `json:"urgency"`
		ExpiresIn    string            `json:"expires_in"`
		Options      []json.RawMessage `json:"options" api:"items=string|object"`
		Recommended  *int              `json:"recommended"`
		Confidence   *string           `json:"confidence"`
		Stakes       *string           `json:"stakes"`
		Replaces     []int64           `json:"replaces"`
		Additional   bool              `json:"additional"`
		Confirm      bool              `json:"confirm"`
	} `json:"request"`
	Recipients []string `json:"recipients" api:"hidden"`
}

type createRequestBody struct {
	_           struct{}          `api:"name=RequestIn,optional"`
	Content     string            `json:"content"`
	Summary     string            `json:"summary"`
	ReplyTo     *int64            `json:"reply_to" api:"null"`
	Recipients  []string          `json:"recipients"`
	To          []string          `json:"to" api:"hidden"`
	Options     []json.RawMessage `json:"options" api:"items=string|object"`
	Recommended *int              `json:"recommended" api:"null"`
}

type reactionBody struct {
	_        struct{} `api:"name=ReactionIn,optional"`
	Emoji    string   `json:"emoji"`
	Reaction string   `json:"reaction" api:"hidden"`
	Action   string   `json:"action" api:"hidden"`
	Remove   bool     `json:"remove" api:"hidden"`
}
