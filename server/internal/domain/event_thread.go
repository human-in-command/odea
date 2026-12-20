package domain

import "strings"

// OpenedEvent records the creation of a thread.
type OpenedEvent struct {
	Actor      EventActor `json:"actor"`
	Launch     bool       `json:"launch,omitempty"`
	Outside    bool       `json:"outside,omitempty"`
	ThreadType string     `json:"thread_type,omitempty"`
	With       []string   `json:"with,omitempty"`
}

func (OpenedEvent) Kind() EventKind { return EventKindOpened }
func (OpenedEvent) threadEvent()    {}

// Required verifies that OpenedEvent has an actor name.
func (e OpenedEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// GoalEvent records a thread goal being set, replaced, or reconfirmed.
type GoalEvent struct {
	Actor     EventActor `json:"actor"`
	Confirmed bool       `json:"confirmed,omitempty"`
	Goal      string     `json:"goal"`
	Previous  string     `json:"previous,omitempty"`
}

func (GoalEvent) Kind() EventKind { return EventKindGoal }
func (GoalEvent) threadEvent()    {}

// Required verifies that GoalEvent has an actor name and a goal.
func (e GoalEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Goal) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// UnansweredRequest summarizes a pending request at the time a thread was closed.
type UnansweredRequest struct {
	Recipients []string `json:"recipients,omitempty"`
	RequestID  int64    `json:"request_id"`
}

// ClosedEvent records the voluntary closing of a thread.
type ClosedEvent struct {
	Actor      EventActor          `json:"actor"`
	ByCreator  bool                `json:"by_creator,omitempty"`
	Conclusion string              `json:"conclusion,omitempty"`
	Creator    string              `json:"creator,omitempty"`
	Unanswered []UnansweredRequest `json:"unanswered,omitempty"`
}

func (ClosedEvent) Kind() EventKind { return EventKindClosed }
func (ClosedEvent) threadEvent()    {}

// Required verifies that ClosedEvent has an actor name.
func (e ClosedEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// ClosedColdEvent records automatic thread closure after inactivity.
type ClosedColdEvent struct {
	Days     int    `json:"days"`
	DaysText string `json:"days_text,omitempty"`
	HasDays  bool   `json:"-"`
	Reason   string `json:"reason,omitempty"`
	ThreadID int64  `json:"thread_id,omitempty"`
}

func (ClosedColdEvent) Kind() EventKind { return EventKindClosedCold }
func (ClosedColdEvent) threadEvent()    {}

// Required verifies that ClosedColdEvent carries a day count.
func (e ClosedColdEvent) Required() error {
	if !e.HasDays {
		return ErrIncompleteEvent
	}
	return nil
}

// CancelledWakeupItem names a wake-up cancelled when a thread closes without agents.
type CancelledWakeupItem struct {
	Number int    `json:"number"`
	Start  string `json:"start"`
}

// ClosedNoAgentEvent records automatic thread closure when no active agents remain.
type ClosedNoAgentEvent struct {
	Reason  string                `json:"reason,omitempty"`
	Wakeups []CancelledWakeupItem `json:"wakeups"`
}

func (ClosedNoAgentEvent) Kind() EventKind { return EventKindClosedNoAgent }
func (ClosedNoAgentEvent) threadEvent()    {}

// Required verifies ClosedNoAgentEvent (wakeups may be empty).
func (ClosedNoAgentEvent) Required() error { return nil }

// ReopenedEvent records a closed thread being reopened.
type ReopenedEvent struct {
	Actor  EventActor `json:"actor"`
	Reason string     `json:"reason"`
}

func (ReopenedEvent) Kind() EventKind { return EventKindReopened }
func (ReopenedEvent) threadEvent()    {}

// Required verifies that ReopenedEvent has an actor name and reason.
func (e ReopenedEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Reason) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// RenamedEvent records a thread title rename or a session role rename.
type RenamedEvent struct {
	Actor     EventActor `json:"actor"`
	HasAccess bool       `json:"-"`
	New       string     `json:"new,omitempty"`
	Old       string     `json:"old,omitempty"`
	Role      string     `json:"role,omitempty"`
	Session   string     `json:"session,omitempty"`
}

func (RenamedEvent) Kind() EventKind { return EventKindRenamed }
func (RenamedEvent) threadEvent()    {}

// Required verifies that RenamedEvent is not an access change and has its required fields.
func (e RenamedEvent) Required() error {
	if e.HasAccess {
		return ErrIncompleteEvent
	}
	if strings.TrimSpace(e.Session) != "" {
		if strings.TrimSpace(e.Role) == "" || strings.TrimSpace(e.Actor.Name) == "" {
			return ErrIncompleteEvent
		}
		return nil
	}
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Old) == "" || strings.TrimSpace(e.New) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// MandateEvent records the transfer or holding of the human speaking mandate.
type MandateEvent struct {
	Actor        EventActor `json:"actor"`
	HumanSpokeAt string     `json:"human_spoke_at,omitempty"`
	Line         string     `json:"line,omitempty"`
}

func (MandateEvent) Kind() EventKind { return EventKindMandate }
func (MandateEvent) threadEvent()    {}

// Required verifies that MandateEvent has an actor name.
func (e MandateEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" {
		return ErrIncompleteEvent
	}
	return nil
}
