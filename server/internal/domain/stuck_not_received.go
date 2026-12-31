package domain

import (
	"strings"
	"time"
)

// A session counts as online while its heartbeat is fresh; delivery is at fault once thread receipts stay behind a message of its open thread beyond a few minutes (#1039).
// Silence itself is never a fault.
const (
	DefaultNotReceivedMaxOnlineAge = 5 * time.Minute
	DefaultNotReceivedMinLag       = 5 * time.Minute

	// A message written by a session that the successor replaced is never a missed delivery (#2187).
	// The bound keeps the recursive lookup finite and cheap.
	RelayLineageMaxDepth = 20

	// Shared by the message screen and the not-received detector, so both apply exactly one busy rule.
	ActivityStaleWindow = 600 * time.Second
	InTurnBusyWindow    = 180 * time.Second
)

// Mirrors deliveryEl in the message card (web/js/messages/messages-card.ts).
type DeliveryLevel string

const (
	DeliveryLevelWaiting   DeliveryLevel = "waiting"
	DeliveryLevelDelivered DeliveryLevel = "delivered"
	DeliveryLevelBusy      DeliveryLevel = "busy"
	DeliveryLevelRead      DeliveryLevel = "read"
)

type MessageDeliveryInput struct {
	MessageID      int64
	ReceivedUpto   int64
	ReadsFrom      int64
	InboxMsgCursor int64
	Busy           bool
	Deliverable    bool
}

type RecipientDeliveryState struct {
	Ended           bool
	Hibernated      bool
	Held            bool
	MachineRetired  bool
	PushPaused      bool
	DeliveryBlocked string
	Deliverer       string
	LastSeenAt      time.Time
	HeartbeatAt     *time.Time
}

func RecipientDeliverable(st RecipientDeliveryState, now time.Time) bool {
	if st.Ended || st.Hibernated || st.Held || st.MachineRetired || st.PushPaused {
		return false
	}
	if strings.TrimSpace(st.DeliveryBlocked) != "" {
		return false
	}
	if st.Deliverer != "connector" {
		return false
	}
	ref := st.LastSeenAt
	if st.HeartbeatAt != nil {
		ref = *st.HeartbeatAt
	}
	return !ref.IsZero() && !ref.Before(now.Add(-ConnectorPulseWindow))
}

// The domain never reads a clock: every comparison timestamp is handed in by the caller.
func MessageDeliveryLevel(in MessageDeliveryInput) DeliveryLevel {
	if in.ReceivedUpto >= in.MessageID && in.MessageID >= in.ReadsFrom {
		return DeliveryLevelRead
	}
	if in.Deliverable && in.MessageID >= in.ReadsFrom && in.MessageID > in.InboxMsgCursor {
		if in.Busy {
			return DeliveryLevelBusy
		}
		return DeliveryLevelDelivered
	}
	return DeliveryLevelWaiting
}

type MessageNotReceivedInput struct {
	LastSeenAt   time.Time
	LaggingSince *time.Time
	Level        DeliveryLevel
	LastBusyAt   *time.Time
}

// Delivered to an agent at rest, a message alerts after minLag, counted from the return to rest (LastBusyAt), not from message creation.
// Delivered to a busy agent is never a failure.
// A read message cannot arrive here: the receipts already passed it.
func EvaluateMessageNotReceived(in MessageNotReceivedInput, now time.Time, maxOnlineAge, minLag time.Duration) (time.Duration, bool) {
	if in.LastSeenAt.IsZero() || now.Sub(in.LastSeenAt) > maxOnlineAge {
		return 0, false
	}
	if in.LaggingSince == nil {
		return 0, false
	}
	switch in.Level {
	case DeliveryLevelBusy:
		// delivered, agent busy: never a failure; the acknowledgement arrives
		// at the end of the turn.
		return 0, false
	case DeliveryLevelRead:
		return 0, false
	}
	start := *in.LaggingSince
	if in.Level == DeliveryLevelDelivered && in.LastBusyAt != nil && in.LastBusyAt.After(start) {
		start = *in.LastBusyAt
	}
	lag := now.Sub(start)
	if lag < minLag {
		return 0, false
	}
	return lag, true
}

// The domain does not import ports, so the facts travel as a plain struct.
type PresenceFacts struct {
	InTurn        *bool
	ActivityState string
	ActivityAt    *time.Time
	LastSeenAt    time.Time
	Background    bool
	PulseState    string
	LastPulseAt   *time.Time
	Presence      string
	Ended         bool
}

func SessionBusy(f PresenceFacts, now time.Time) bool {
	if onlyBackground(f, now) {
		return false
	}
	if NormalizeActivityState(f.ActivityState) == "working" && !activityStale(f, now) {
		return true
	}
	return f.InTurn != nil && *f.InTurn && !f.LastSeenAt.IsZero() &&
		now.Sub(f.LastSeenAt) <= InTurnBusyWindow
}

func activityStale(f PresenceFacts, now time.Time) bool {
	if f.Ended {
		return false
	}
	ref := f.ActivityAt
	if ref == nil && !f.LastSeenAt.IsZero() {
		t := f.LastSeenAt
		ref = &t
	}
	return ref != nil && now.Sub(*ref) > ActivityStaleWindow
}

func NormalizeActivityState(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "travaille":
		return "working"
	case "attend":
		return "waiting"
	case "inactif":
		return "idle"
	case "inconnu":
		return "unknown"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}
