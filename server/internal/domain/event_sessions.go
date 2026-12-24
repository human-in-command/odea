package domain

import "strings"

type LaunchEvent struct {
	Action      int64      `json:"action,omitempty"`
	ActionRaw   string     `json:"-"`
	Actor       EventActor `json:"actor"`
	Isolation   string     `json:"isolation,omitempty"`
	Machine     string     `json:"machine,omitempty"`
	Mode        string     `json:"mode,omitempty"`
	Model       string     `json:"model,omitempty"`
	ModelSource string     `json:"model_source,omitempty"`
	Reasoning   string     `json:"reasoning,omitempty"`
	Role        string     `json:"role,omitempty"`
	Tool        string     `json:"tool,omitempty"`
	Where       string     `json:"where,omitempty"`
}

func (LaunchEvent) Kind() EventKind { return EventKindLaunch }
func (LaunchEvent) threadEvent()    {}

func (e LaunchEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

type LaunchDoneEvent struct {
	Action        int64  `json:"action,omitempty"`
	ActionRaw     string `json:"-"`
	Machine       string `json:"machine,omitempty"`
	SilentSeconds *int   `json:"silent_seconds,omitempty"`
	Tool          string `json:"tool,omitempty"`
	Where         string `json:"where,omitempty"`
}

func (LaunchDoneEvent) Kind() EventKind { return EventKindLaunchDone }
func (LaunchDoneEvent) threadEvent()    {}

func (LaunchDoneEvent) Required() error { return nil }

// LaunchFailedEvent records a failed or refused session launch.
type LaunchFailedEvent struct {
	AbandonedAuto  int                `json:"abandoned_auto,omitempty"`
	Action         int64              `json:"action,omitempty"`
	ActionRaw      string             `json:"-"`
	Label          string             `json:"label,omitempty"`
	Machine        string             `json:"machine,omitempty"`
	Model          string             `json:"model,omitempty"`
	OriginThreadID int64              `json:"origin_thread_id,omitempty"`
	Path           string             `json:"path,omitempty"`
	Provider       string             `json:"provider,omitempty"`
	Reason         string             `json:"reason"`
	ReasonCode     string             `json:"reason_code,omitempty"`
	RefusalKind    string             `json:"kind,omitempty"`
	Refusals       []ChainRefusal     `json:"refusals,omitempty"`
	Repository     string             `json:"repository,omitempty"`
	ResetsAt       string             `json:"resets_at,omitempty"`
	Role           string             `json:"role,omitempty"`
	SessionID      int64              `json:"session_id,omitempty"`
	SignIn         bool               `json:"sign_in,omitempty"`
	State          LaunchFailureState `json:"state,omitempty"`
	TargetThreadID int64              `json:"target_thread_id,omitempty"`
	Tool           string             `json:"tool,omitempty"`
}

func (LaunchFailedEvent) Kind() EventKind { return EventKindLaunchFailed }
func (LaunchFailedEvent) threadEvent()    {}

func (e LaunchFailedEvent) Required() error {
	// The automatic-handoff breaker line carries its count, not a reason.
	if strings.TrimSpace(e.Reason) == "" && e.AbandonedAuto == 0 {
		return ErrIncompleteEvent
	}
	return nil
}

type EndRequestedEvent struct {
	Action    int64      `json:"action,omitempty"`
	ActionRaw string     `json:"-"`
	Actor     EventActor `json:"actor"`
	Comment   string     `json:"comment,omitempty"`
	Reason    string     `json:"reason,omitempty"`
	Session   string     `json:"session"`
}

func (EndRequestedEvent) Kind() EventKind { return EventKindEndRequested }
func (EndRequestedEvent) threadEvent()    {}

func (e EndRequestedEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Session) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

type EndDoneEvent struct {
	Action    int64  `json:"action,omitempty"`
	ActionRaw string `json:"-"`
	Session   string `json:"session"`
}

func (EndDoneEvent) Kind() EventKind { return EventKindEndDone }
func (EndDoneEvent) threadEvent()    {}

func (e EndDoneEvent) Required() error {
	if strings.TrimSpace(e.Session) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// EndFailedEvent records a failed session termination.
type EndFailedEvent struct {
	Action    int64  `json:"action,omitempty"`
	ActionRaw string `json:"-"`
	Reason    string `json:"reason"`
	Session   string `json:"session,omitempty"`
}

func (EndFailedEvent) Kind() EventKind { return EventKindEndFailed }
func (EndFailedEvent) threadEvent()    {}

func (e EndFailedEvent) Required() error {
	// An action that failed before any session was known names only the action.
	if (strings.TrimSpace(e.Session) == "" && e.Action == 0) || strings.TrimSpace(e.Reason) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// EndWarnedEvent records a grace-period warning before terminating a threadless session.
type EndWarnedEvent struct {
	Minutes float64 `json:"minutes"`
	Session string  `json:"session"`
}

func (EndWarnedEvent) Kind() EventKind { return EventKindEndWarned }
func (EndWarnedEvent) threadEvent()    {}

func (e EndWarnedEvent) Required() error {
	if strings.TrimSpace(e.Session) == "" {
		return ErrIncompleteEvent
	}
	return nil
}
