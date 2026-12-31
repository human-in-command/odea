package httpx

import (
	"encoding/json"
	"strconv"

	"odea/server/internal/domain"
)

// Fields follow the sorted JSON names the former map encoder used; the derived spaces are
// present only once For You has tagged the card.

// PermissionRequestCard is an open permission request of a session.
type PermissionRequestCard struct {
	*ForYouSpaces
	ForYouItemContext
	AgentType        *string  `json:"agent_type"`
	Command          string   `json:"command"`
	CommandTruncated bool     `json:"command_truncated"`
	Description      *string  `json:"description"`
	ExpiresOn        *string  `json:"expires_on"`
	Handle           string   `json:"handle"`
	ID               int64    `json:"id"`
	Input            string   `json:"input"`
	InputSHA256      *string  `json:"input_sha256"`
	InputTruncated   bool     `json:"input_truncated"`
	Kind             string   `json:"kind"`
	Machine          string   `json:"machine"`
	Options          []string `json:"options"`
	Repo             *string  `json:"repo"`
	RequestID        string   `json:"request_id"`
	RequestedOn      string   `json:"requested_on"`
	SessionCode      string   `json:"session_code"`
	SessionID        int64    `json:"session_id"`
	SessionRole      *string  `json:"session_role"`
	Since            string   `json:"since"`
	State            string   `json:"state"`
	Tool             *string  `json:"tool"`
	Type             string   `json:"type"`
}

// PermissionWaitCard is a session blocked on a permission: from its wait
// action (source "action") or read from live activity (source "activity").
type PermissionWaitCard struct {
	*ForYouSpaces
	ForYouItemContext
	AgentType   *string          `json:"agent_type"`
	Description *string          `json:"description"`
	Handle      string           `json:"handle"`
	ID          PermissionWaitID `json:"id"`
	Instruction string           `json:"instruction"`
	Machine     string           `json:"machine"`
	Repo        *string          `json:"repo"`
	RequestedOn string           `json:"requested_on,omitempty"`
	Seen        bool             `json:"seen"`
	SessionCode string           `json:"session_code"`
	SessionID   int64            `json:"session_id"`
	SessionRole *string          `json:"session_role"`
	Since       string           `json:"since"`
	Source      string           `json:"source"`
	Tool        *string          `json:"tool"`
	Type        string           `json:"type"`
}

// PermissionWaitID is the number of the wait action, or "activity-<session>"
// for a wait read from live activity, which has no action.
type PermissionWaitID struct {
	action          int64
	activitySession int64
}

func NewPermissionWaitActionID(action int64) PermissionWaitID {
	return PermissionWaitID{action: action}
}

func NewPermissionWaitActivityID(sessionID int64) PermissionWaitID {
	return PermissionWaitID{activitySession: sessionID}
}

func (PermissionWaitID) WebContractType() string { return "string | number" }

func (id PermissionWaitID) MarshalJSON() ([]byte, error) {
	if id.activitySession != 0 {
		return json.Marshal("activity-" + strconv.FormatInt(id.activitySession, 10))
	}
	return json.Marshal(id.action)
}

// PermissionCard is one card of the permission lists: exactly one of the two
// shapes is set.
type PermissionCard struct {
	request *PermissionRequestCard
	wait    *PermissionWaitCard
}

func NewPermissionRequestCard(req *PermissionRequestCard) PermissionCard {
	return PermissionCard{request: req}
}

func NewPermissionWaitCard(wait *PermissionWaitCard) PermissionCard {
	return PermissionCard{wait: wait}
}

func (c PermissionCard) Request() *PermissionRequestCard { return c.request }

func (c PermissionCard) Wait() *PermissionWaitCard { return c.wait }

func (PermissionCard) WebContractType() string { return "PermissionRequestCard | PermissionWaitCard" }

func (c PermissionCard) MarshalJSON() ([]byte, error) {
	if c.wait != nil {
		return json.Marshal(c.wait)
	}
	return json.Marshal(c.request)
}

func (c PermissionCard) SpacedSessionID() int64 {
	if c.wait != nil {
		return c.wait.SessionID
	}
	return c.request.SessionID
}

func (c PermissionCard) Since() string {
	if c.wait != nil {
		return c.wait.Since
	}
	return c.request.Since
}

func (c PermissionCard) Spaces() *ForYouSpaces {
	if c.wait != nil {
		return c.wait.ForYouSpaces
	}
	return c.request.ForYouSpaces
}

func (c PermissionCard) SpaceSet() domain.SpaceSet {
	if s := c.Spaces(); s != nil {
		return s.SpaceSet()
	}
	return domain.SpaceSet{}
}

func (c *PermissionCard) SetSpaces(set domain.SpaceSet) {
	spaces := &ForYouSpaces{}
	spaces.SetSpaces(set)
	if c.wait != nil {
		c.wait.ForYouSpaces = spaces
		return
	}
	c.request.ForYouSpaces = spaces
}
