package domain

import (
	"strings"
	"time"
)

// The reasons carried with SessionStateWillNotAnswer (#895), in the order in which they win.
const (
	// AnswerReasonSubscriptionSuspended: the owner suspended the subscription
	// the session draws on; nothing will serve it until it is resumed.
	AnswerReasonSubscriptionSuspended = "subscription_suspended"
	// AnswerReasonSubscriptionPaused: the subscription is out of credit or
	// paused for a quota window, possibly until a known time.
	AnswerReasonSubscriptionPaused = "subscription_paused"
)

// SessionAnswerInput is what the server measured about one open session: every
// field is a reading (database, presence store, tool counters), never an
// inference from an error message. A nil reading means unknown, and unknown is
// never "will not answer".
type SessionAnswerInput struct {
	Now time.Time
	// State is the structural state derived from the runtime: listening, busy,
	// unreachable, inactive, ended, or hibernated when the caller knows it.
	State SessionState
	// Suspended: the session draws on a subscription its owner suspended.
	Suspended bool
	// CreditPaused: the session draws on a subscription out of credit or paused
	// for a quota window, with CreditPausedUntil the end of that pause when the
	// reading carries one.
	CreditPaused      bool
	CreditPausedUntil *time.Time
}

// SessionAnswer is the state to show and, when the session will not answer, why
// and until when.
type SessionAnswer struct {
	State  SessionState
	Reason string
	Until  *time.Time
}

func (a SessionAnswer) WillAnswer() bool { return a.State != SessionStateWillNotAnswer }

// DecideSessionAnswer decides, for one open session, whether it will answer for
// now and why not. Every surface shows this state: the pulse, the session sheet
// and the interface read this rule, so it exists once.
//
// The order matters. A terminated session, or one whose host is out of reach,
// says nothing about its subscription: that stays the fact to show. Then the
// subscription comes before hibernation: a sleeping session whose subscription
// is suspended would not wake either, and it is the one believed reachable.
// Anything else answers.
//
// A turn that measures nothing is deliberately not a reason: no capability says
// whether a tool counts its usage during the turn or only at its end, so the
// server cannot tell a stalled turn from a working one (#895).
func DecideSessionAnswer(in SessionAnswerInput) SessionAnswer {
	state := strings.ToLower(strings.TrimSpace(string(in.State)))
	switch state {
	case "ended", "unreachable", "inactive":
		return SessionAnswer{State: in.State}
	}
	if in.Suspended {
		return SessionAnswer{State: SessionStateWillNotAnswer, Reason: AnswerReasonSubscriptionSuspended}
	}
	// An end already behind us leaves the subscription free to serve again:
	// answer now rather than wait for the sweeper to notice.
	if in.CreditPaused && (in.CreditPausedUntil == nil || in.CreditPausedUntil.After(in.Now)) {
		return SessionAnswer{State: SessionStateWillNotAnswer, Reason: AnswerReasonSubscriptionPaused, Until: in.CreditPausedUntil}
	}
	if state == "hibernated" {
		return SessionAnswer{State: SessionStateHibernated}
	}
	return SessionAnswer{State: in.State}
}

// ConnectorPulseWindow is the maximum age of a connector heartbeat or pulse
// before a session is no longer considered actively listening.
const ConnectorPulseWindow = 90 * time.Second

// StructuralLiveStateInput holds the pure runtime facts used by
// StructuralSessionLiveState to determine a session's structural state.
type StructuralLiveStateInput struct {
	EndedAt          *time.Time
	Deliverer        *string
	HeartbeatAt      *time.Time
	LastSeenAt       *time.Time
	HasPresence      bool
	InTurn           *bool
	ActivityState    string
	PulseState       string
	WaitingUntil     *time.Time
	LastPulseAt      *time.Time
	ActivityAt       *time.Time
	PresenceSeenAt   time.Time
	Background       bool
	SelfPresence     string
	HasDisconnection bool
	DeliveryBlocked  string
	InactiveAfterMin int
	Hibernated       bool
}

// StructuralSessionLiveState returns what the runtime alone says — a deliverer,
// a heartbeat, a presence, a disconnection — before the answer rule looks at
// the subscription and the measured progress.
func StructuralSessionLiveState(now time.Time, in StructuralLiveStateInput) SessionState {
	if in.Hibernated {
		// A sleeping session has ended its process on purpose: that is the
		// hibernation, not a termination. Its host out of reach stays the fact
		// to show, as everywhere else.
		if in.HasDisconnection || strings.TrimSpace(in.DeliveryBlocked) != "" {
			return SessionStateUnreachable
		}
		return SessionStateHibernated
	}
	if in.EndedAt != nil {
		return SessionStateEnded
	}
	if in.HasDisconnection {
		return SessionStateUnreachable
	}
	if strings.TrimSpace(in.DeliveryBlocked) != "" {
		return SessionStateUnreachable
	}
	if in.HasPresence {
		switch DecideSessionWorkState(PresenceFacts{
			InTurn: in.InTurn, ActivityState: in.ActivityState, ActivityAt: in.ActivityAt,
			LastSeenAt: in.PresenceSeenAt, Background: in.Background,
			PulseState: in.PulseState, LastPulseAt: in.LastPulseAt, Presence: in.SelfPresence,
		}, now) {
		case SessionWorkStateWorking:
			return SessionStateBusy
		case SessionWorkStateWaiting, SessionWorkStateBackground:
			return SessionStateListening
		}
		if (in.WaitingUntil != nil && in.WaitingUntil.After(now)) ||
			(in.LastPulseAt != nil && now.Sub(*in.LastPulseAt) <= ConnectorPulseWindow) {
			return SessionStateListening
		}
	}
	if in.Deliverer != nil && *in.Deliverer == "connector" && in.HeartbeatAt != nil && now.Sub(*in.HeartbeatAt) <= ConnectorPulseWindow {
		return SessionStateListening
	}
	if in.InactiveAfterMin > 0 {
		threshold := time.Duration(in.InactiveAfterMin) * time.Minute
		if in.LastSeenAt == nil || now.Sub(*in.LastSeenAt) > threshold {
			return SessionStateInactive
		}
	}
	return SessionStateUnreachable
}

// SessionWarningInput holds the pure facts used by SessionWarningCode to decide
// whether a session carries a warning notice.
type SessionWarningInput struct {
	Owned        bool
	Ended        bool
	Hibernated   bool
	HasDeliverer bool
}

// SessionWarningCode returns the warning notice for a session, or "" when none applies.
// An ended, foreign, or hibernated session never gets NoticeNoPushDeliverer.
func SessionWarningCode(in SessionWarningInput) NoticeCode {
	if !in.Owned || in.Ended || in.Hibernated || in.HasDeliverer {
		return ""
	}
	return NoticeNoPushDeliverer
}
