package domain

import (
	"strings"
	"time"
)

const (
	AnswerReasonSubscriptionSuspended = "subscription_suspended"
	AnswerReasonSubscriptionPaused    = "subscription_paused"
)

// Every field is a reading (database, presence store, tool counters), never an inference from an error message.
// A nil reading means unknown, and unknown is never "will not answer".
type SessionAnswerInput struct {
	Now               time.Time
	State             SessionState
	Suspended         bool
	CreditPaused      bool
	CreditPausedUntil *time.Time
}

type SessionAnswer struct {
	State  SessionState
	Reason string
	Until  *time.Time
}

func (a SessionAnswer) WillAnswer() bool { return a.State != SessionStateWillNotAnswer }

// Every surface shows this state, so the rule exists once. The order matters: a terminated or unreachable session says nothing of its subscription, and the subscription comes before hibernation.
// A turn that measures nothing is deliberately not a reason: no capability says whether a tool counts its usage during the turn or only at its end, so a stalled turn cannot be told from a working one (#895).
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

const ConnectorPulseWindow = 90 * time.Second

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

type SessionWarningInput struct {
	Owned        bool
	Ended        bool
	Hibernated   bool
	HasDeliverer bool
}

func SessionWarningCode(in SessionWarningInput) NoticeCode {
	if !in.Owned || in.Ended || in.Hibernated || in.HasDeliverer {
		return ""
	}
	return NoticeNoPushDeliverer
}
