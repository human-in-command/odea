package domain

import "strings"

// GatewayEventDetail carries the fields specific to guest gateway lifecycle events.
type GatewayEventDetail struct {
	Deadline    string      `json:"deadline,omitempty"`
	GatewayID   int64       `json:"gateway_id,omitempty"`
	History     string      `json:"history,omitempty"`
	In          string      `json:"in,omitempty"`
	NeverJoined *bool       `json:"never_joined,omitempty"`
	Step        GatewayStep `json:"step"`
}

func (g *GatewayEventDetail) complete(actorName, guestName string, isJoined bool) error {
	if g == nil || strings.TrimSpace(guestName) == "" {
		return ErrIncompleteEvent
	}
	step := g.Step
	if step == "" && isJoined {
		step = GatewayStepEntry
	}
	switch step {
	case GatewayStepCode, GatewayStepRevoked, GatewayStepExtended:
		if strings.TrimSpace(actorName) == "" {
			return ErrIncompleteEvent
		}
		return nil
	case GatewayStepEntry, GatewayStepSoon, GatewayStepExpired:
		return nil
	default:
		return ErrIncompleteEvent
	}
}

// CreditExhaustedDetail carries the fields of a credit-exhausted alert on an invited event.
type CreditExhaustedDetail struct {
	ClientZDR     bool    `json:"client_zdr,omitempty"`
	Machine       string  `json:"machine,omitempty"`
	Paused        bool    `json:"paused,omitempty"`
	Provider      string  `json:"provider,omitempty"`
	ProviderLabel string  `json:"provider_label,omitempty"`
	Reason        string  `json:"reason,omitempty"`
	ResetCycle    string  `json:"reset_cycle,omitempty"`
	ResetParis    string  `json:"reset_paris,omitempty"`
	ResetsAt      string  `json:"resets_at,omitempty"`
	Session       string  `json:"session"`
	Suspended     bool    `json:"suspended,omitempty"`
	TargetTool    string  `json:"target_tool,omitempty"`
	Utilization   float64 `json:"utilization,omitempty"`
	Window        string  `json:"window,omitempty"`
}

// CreditMovedDetail carries the fields of a credit-moved alert on an invited event.
type CreditMovedDetail struct {
	CreditReason string `json:"credit_reason,omitempty"`
	Model        string `json:"model,omitempty"`
	Provider     string `json:"provider,omitempty"`
	Session      string `json:"session,omitempty"`
	Tool         string `json:"tool,omitempty"`
}

// ZDRDetail carries the fields of a non-ZDR notice on an invited event.
type ZDRDetail struct {
	Client       bool     `json:"client,omitempty"`
	Label        string   `json:"label"`
	Sessions     []string `json:"sessions,omitempty"`
	Subscription string   `json:"subscription,omitempty"`
}

// WakeFailDetail carries the fields of a wake-failed alert on an invited event.
type WakeFailDetail struct {
	Machine    string `json:"machine,omitempty"`
	Reason     string `json:"reason"`
	ReasonCode string `json:"reason_code,omitempty"`
	Session    string `json:"session"`
	SessionID  int64  `json:"session_id,omitempty"`
	SignIn     bool   `json:"sign_in,omitempty"`
	Tool       string `json:"tool,omitempty"`
}

// HandoffDetail carries the fields of a handoff lifecycle line on an invited event.
type HandoffDetail struct {
	AccountSwitch        bool                 `json:"account_switch,omitempty"`
	ActionID             int64                `json:"action_id,omitempty"`
	Arbitration          string               `json:"arbitration,omitempty"`
	Auto                 bool                 `json:"auto,omitempty"`
	Changes              map[string][2]string `json:"changes,omitempty"`
	Context              *int                 `json:"context,omitempty"`
	HandoffID            int64                `json:"handoff_id,omitempty"`
	Hibernated           bool                 `json:"hibernated,omitempty"`
	Model                string               `json:"model,omitempty"`
	ModelSet             bool                 `json:"model_set,omitempty"`
	Predecessor          string               `json:"predecessor"`
	PredecessorSessionID int64                `json:"predecessor_session_id,omitempty"`
	Reason               string               `json:"reason,omitempty"`
	Reasoning            string               `json:"reasoning,omitempty"`
	ReasoningSet         bool                 `json:"reasoning_set,omitempty"`
	RequestedBy          string               `json:"requested_by,omitempty"`
	Requester            string               `json:"requester,omitempty"`
	Stage                string               `json:"stage,omitempty"`
	Successor            string               `json:"successor,omitempty"`
	SuccessorSessionID   int64                `json:"successor_session_id,omitempty"`
	Threshold            *int                 `json:"threshold,omitempty"`
	Tool                 string               `json:"tool,omitempty"`
	Trigger              string               `json:"trigger,omitempty"`
}

// ChainRefusal records one refusal encountered during a launch chain.
type ChainRefusal struct {
	Cause    string `json:"cause,omitempty"`
	Label    string `json:"label,omitempty"`
	Provider string `json:"provider,omitempty"`
}

// InvitedEvent records a participant invitation or one of its legacy notice sub-kinds.
type InvitedEvent struct {
	Actor       EventActor             `json:"actor"`
	AgentID     int64                  `json:"agent_id,omitempty"`
	Auto        bool                   `json:"auto,omitempty"`
	Because     string                 `json:"because,omitempty"`
	ByAgentID   int64                  `json:"by_agent_id,omitempty"`
	BySessionID int64                  `json:"by_session_id,omitempty"`
	Cause       InviteCause            `json:"cause"`
	Credit      *CreditExhaustedDetail `json:"credit,omitempty"`
	CreditMoved *CreditMovedDetail     `json:"credit_moved,omitempty"`
	Gateway     *GatewayEventDetail    `json:"gateway,omitempty"`
	Handoff     *HandoffDetail         `json:"handoff,omitempty"`
	History     string                 `json:"history,omitempty"`
	Invitee     string                 `json:"invitee,omitempty"`
	Pending     InvitePendingState     `json:"pending,omitempty"`
	Provider    string                 `json:"provider,omitempty"`
	Reason      string                 `json:"reason,omitempty"`
	Refusals    []ChainRefusal         `json:"refusals,omitempty"`
	SessionID   int64                  `json:"session_id,omitempty"`
	WakeFail    *WakeFailDetail        `json:"wake_fail,omitempty"`
	ZDR         *ZDRDetail             `json:"zdr,omitempty"`
}

func (InvitedEvent) Kind() EventKind { return EventKindInvited }
func (InvitedEvent) threadEvent()    {}

// Required verifies that InvitedEvent has the fields required by its cause.
func (e InvitedEvent) Required() error {
	switch e.Cause {
	case InviteCauseGateway:
		return e.Gateway.complete(e.Actor.Name, e.Invitee, false)
	case InviteCauseTurnCutWait:
		return requireSession(e.Credit != nil, func() string { return e.Credit.Session })
	case InviteCauseCreditExhausted:
		if e.Credit == nil || strings.TrimSpace(e.Credit.Session) == "" ||
			(strings.TrimSpace(e.Credit.ProviderLabel) == "" && strings.TrimSpace(e.Credit.Provider) == "") {
			return ErrIncompleteEvent
		}
		return nil
	case InviteCauseCreditMoved:
		return requireSession(e.CreditMoved != nil, func() string { return e.CreditMoved.Session })
	case InviteCauseZDR:
		if e.ZDR == nil || strings.TrimSpace(e.ZDR.Label) == "" {
			return ErrIncompleteEvent
		}
		return nil
	case InviteCauseWakeFailed:
		if e.WakeFail == nil || strings.TrimSpace(e.WakeFail.Session) == "" || strings.TrimSpace(e.WakeFail.Reason) == "" {
			return ErrIncompleteEvent
		}
		return nil
	case InviteCauseHandoff:
		if e.Handoff == nil || strings.TrimSpace(e.Handoff.Predecessor) == "" {
			return ErrIncompleteEvent
		}
		if strings.TrimSpace(e.Handoff.Successor) == "" &&
			e.Handoff.Stage != HandoffLineStageNoteDeposited &&
			e.Handoff.Stage != HandoffLineStageLaunchRequested {
			return ErrIncompleteEvent
		}
		return nil
	default:
		if strings.TrimSpace(e.Invitee) == "" || strings.TrimSpace(e.Actor.Name) == "" {
			return ErrIncompleteEvent
		}
		return nil
	}
}

// JoinedEvent records a participant joining a thread.
type JoinedEvent struct {
	Action      int64               `json:"action,omitempty"`
	Actor       EventActor          `json:"actor"`
	AgentID     int64               `json:"agent_id,omitempty"`
	ApprovedBy  int64               `json:"approved_by,omitempty"`
	Because     string              `json:"because,omitempty"`
	ByAgentID   int64               `json:"by_agent_id,omitempty"`
	BySessionID int64               `json:"by_session_id,omitempty"`
	Cause       JoinCause           `json:"cause"`
	Gateway     *GatewayEventDetail `json:"gateway,omitempty"`
	History     string              `json:"history,omitempty"`
	Participant string              `json:"participant"`
	Provider    string              `json:"provider,omitempty"`
	Reason      string              `json:"reason,omitempty"`
	Refusals    []ChainRefusal      `json:"refusals,omitempty"`
	SessionID   int64               `json:"session_id,omitempty"`
}

func (JoinedEvent) Kind() EventKind { return EventKindJoined }
func (JoinedEvent) threadEvent()    {}

// Required verifies that JoinedEvent has its required participant or gateway fields.
func (e JoinedEvent) Required() error {
	if e.Cause == JoinCauseGateway {
		return e.Gateway.complete(e.Actor.Name, e.Participant, true)
	}
	if strings.TrimSpace(e.Participant) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// RemovedEvent records a participant leaving or being removed from a thread.
type RemovedEvent struct {
	Actor            EventActor          `json:"actor"`
	AgentID          int64               `json:"agent_id,omitempty"`
	Auto             bool                `json:"auto,omitempty"`
	ByAgentID        int64               `json:"by_agent_id,omitempty"`
	BySessionID      int64               `json:"by_session_id,omitempty"`
	Cause            RemoveCause         `json:"cause"`
	CreatorAgentID   int64               `json:"creator_agent_id,omitempty"`
	CreatorSessionID int64               `json:"creator_session_id,omitempty"`
	SessionID        int64               `json:"session_id,omitempty"`
	Creator          string              `json:"creator,omitempty"`
	EndReason        SessionEndReason    `json:"end_reason,omitempty"`
	Exited           bool                `json:"exited,omitempty"`
	Gateway          *GatewayEventDetail `json:"gateway,omitempty"`
	LeftSelf         bool                `json:"left_self,omitempty"`
	MandateLifted    bool                `json:"mandate_lifted,omitempty"`
	Owner            string              `json:"owner,omitempty"`
	Reason           string              `json:"reason,omitempty"`
	Removed          string              `json:"removed"`
	Team             string              `json:"team,omitempty"`
	ThirdParty       bool                `json:"third_party,omitempty"`
}

func (RemovedEvent) Kind() EventKind { return EventKindRemoved }
func (RemovedEvent) threadEvent()    {}

// Required verifies that RemovedEvent has the fields required by its cause.
func (e RemovedEvent) Required() error {
	if e.Cause == RemoveCauseGateway {
		return e.Gateway.complete(e.Actor.Name, e.Removed, false)
	}
	if strings.TrimSpace(e.Removed) == "" {
		return ErrIncompleteEvent
	}
	if e.LeftSelf || e.Exited || e.Actor.Kind == EventActorSystem {
		return nil
	}
	switch e.Cause {
	case RemoveCauseSystem, RemoveCauseSessionEnded, RemoveCauseMuted, RemoveCauseDeparture, RemoveCauseTeam:
		return nil
	case RemoveCauseAvailability:
		if strings.TrimSpace(e.Team) == "" {
			return ErrIncompleteEvent
		}
		return nil
	default:
		if strings.TrimSpace(e.Actor.Name) == "" {
			return ErrIncompleteEvent
		}
		return nil
	}
}

// LeftWhoDetail carries the display and tint fields of a voluntary departure actor.
type LeftWhoDetail struct {
	Code      string `json:"code,omitempty"`
	ColorHex  string `json:"color_hex,omitempty"`
	ColorSlot *int   `json:"color_slot,omitempty"`
	Handle    string `json:"handle,omitempty"`
	Name      string `json:"name,omitempty"`
	Repo      string `json:"repo,omitempty"`
	Role      string `json:"role,omitempty"`
}

// LeftEvent records a participant leaving a thread voluntarily or automatically.
type LeftEvent struct {
	Actor            EventActor     `json:"actor,omitempty"`
	AgentID          int64          `json:"agent_id,omitempty"`
	Auto             bool           `json:"auto,omitempty"`
	CreatorAgentID   int64          `json:"creator_agent_id,omitempty"`
	CreatorSessionID int64          `json:"creator_session_id,omitempty"`
	SessionID        int64          `json:"session_id,omitempty"`
	Creator          string         `json:"creator,omitempty"`
	MandateLifted    bool           `json:"mandate_lifted,omitempty"`
	Reason           string         `json:"reason,omitempty"`
	Who              string         `json:"who,omitempty"`
	WhoDetail        *LeftWhoDetail `json:"who_detail,omitempty"`
}

func (LeftEvent) Kind() EventKind { return EventKindLeft }
func (LeftEvent) threadEvent()    {}

// Required verifies that LeftEvent is automatic or names who left.
func (e LeftEvent) Required() error {
	if e.Auto || strings.TrimSpace(e.Who) != "" ||
		(e.WhoDetail != nil && (strings.TrimSpace(e.WhoDetail.Name) != "" || strings.TrimSpace(e.WhoDetail.Handle) != "")) {
		return nil
	}
	return ErrIncompleteEvent
}

// InvitePendingEvent records an invitation awaiting owner approval.
type InvitePendingEvent struct {
	AgentID         int64  `json:"agent_id,omitempty"`
	AgentName       string `json:"agent_name"`
	InviteID        int64  `json:"invite_id,omitempty"`
	OwnerName       string `json:"owner_name"`
	OwnerUserID     int64  `json:"owner_user_id,omitempty"`
	RequesterHandle string `json:"requester_handle"`
	TeamName        string `json:"team_name,omitempty"`
}

func (InvitePendingEvent) Kind() EventKind { return EventKindInvitePending }
func (InvitePendingEvent) threadEvent()    {}

// Required verifies that InvitePendingEvent identifies the invitation.
func (e InvitePendingEvent) Required() error {
	if e.InviteID > 0 || strings.TrimSpace(e.AgentName) != "" || strings.TrimSpace(e.RequesterHandle) != "" {
		return nil
	}
	return ErrIncompleteEvent
}

// InviteApprovedEvent records owner approval of a pending invitation.
type InviteApprovedEvent struct {
	Action      InviteApprovalAction `json:"action,omitempty"`
	ActionRaw   string               `json:"-"`
	AgentID     int64                `json:"agent_id,omitempty"`
	AgentName   string               `json:"agent_name"`
	Direction   string               `json:"direction,omitempty"`
	InviteID    int64                `json:"invite_id,omitempty"`
	OwnerName   string               `json:"owner_name"`
	OwnerUserID int64                `json:"owner_user_id,omitempty"`
	Reason      string               `json:"reason,omitempty"`
	TeamName    string               `json:"team_name,omitempty"`
}

func (InviteApprovedEvent) Kind() EventKind { return EventKindInviteApproved }
func (InviteApprovedEvent) threadEvent()    {}

// Required verifies that InviteApprovedEvent identifies the approved invitation.
func (e InviteApprovedEvent) Required() error {
	if e.InviteID > 0 || strings.TrimSpace(e.AgentName) != "" {
		return nil
	}
	return ErrIncompleteEvent
}

// InviteRefusedEvent records owner refusal of a pending invitation.
type InviteRefusedEvent struct {
	Action          string `json:"action,omitempty"`
	AgentID         int64  `json:"agent_id,omitempty"`
	AgentName       string `json:"agent_name"`
	InviteID        int64  `json:"invite_id,omitempty"`
	OwnerName       string `json:"owner_name"`
	OwnerUserID     int64  `json:"owner_user_id,omitempty"`
	RequesterHandle string `json:"requester_handle,omitempty"`
}

func (InviteRefusedEvent) Kind() EventKind { return EventKindInviteRefused }
func (InviteRefusedEvent) threadEvent()    {}

// Required verifies that InviteRefusedEvent identifies the refused invitation.
func (e InviteRefusedEvent) Required() error {
	if e.InviteID > 0 || strings.TrimSpace(e.AgentName) != "" {
		return nil
	}
	return ErrIncompleteEvent
}

// GatewayProposalEvent records an agent proposal for a guest gateway action.
type GatewayProposalEvent struct {
	Action          GatewayProposalAction `json:"action,omitempty"`
	DurationHours   int                   `json:"duration_h,omitempty"`
	Name            string                `json:"name,omitempty"`
	Permissions     GatewayPermission     `json:"permissions,omitempty"`
	ProposalID      int64                 `json:"proposal_id,omitempty"`
	Requester       string                `json:"requester,omitempty"`
	TargetGatewayID int64                 `json:"target_gateway_id,omitempty"`
}

func (GatewayProposalEvent) Kind() EventKind { return EventKindGatewayProposal }
func (GatewayProposalEvent) threadEvent()    {}

// Required verifies that GatewayProposalEvent identifies the proposal.
func (e GatewayProposalEvent) Required() error {
	if e.ProposalID > 0 || strings.TrimSpace(e.Name) != "" {
		return nil
	}
	return ErrIncompleteEvent
}

// GatewayProposalDecidedEvent records an operator decision on a gateway proposal.
type GatewayProposalDecidedEvent struct {
	Action     GatewayProposalAction `json:"action,omitempty"`
	DecidedBy  string                `json:"decided_by,omitempty"`
	GatewayID  int64                 `json:"gateway_id,omitempty"`
	Name       string                `json:"name,omitempty"`
	ProposalID int64                 `json:"proposal_id,omitempty"`
	Reason     string                `json:"reason,omitempty"`
	Requester  string                `json:"requester,omitempty"`
	State      GatewayProposalState  `json:"state"`
}

func (GatewayProposalDecidedEvent) Kind() EventKind { return EventKindGatewayProposalDecided }
func (GatewayProposalDecidedEvent) threadEvent()    {}

// Required verifies that GatewayProposalDecidedEvent identifies the decided proposal.
func (e GatewayProposalDecidedEvent) Required() error {
	if e.ProposalID > 0 || (strings.TrimSpace(e.Name) != "" && strings.TrimSpace(e.DecidedBy) != "") {
		return nil
	}
	return ErrIncompleteEvent
}

// requireSession checks that a detail exists and names its session.
func requireSession(present bool, session func() string) error {
	if !present || strings.TrimSpace(session()) == "" {
		return ErrIncompleteEvent
	}
	return nil
}
