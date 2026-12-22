package domain

import "strings"

// RequestWithdrawnEvent records the withdrawal of a thread request.
type RequestWithdrawnEvent struct {
	Actor     EventActor `json:"actor"`
	Reason    string     `json:"reason,omitempty"`
	RequestID int64      `json:"request_id,omitempty"`
}

func (RequestWithdrawnEvent) Kind() EventKind { return EventKindRequestWithdrawn }
func (RequestWithdrawnEvent) threadEvent()    {}

// Required verifies that RequestWithdrawnEvent has an actor name.
func (e RequestWithdrawnEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// QuestionClosedEvent records a question request being closed by an actor.
type QuestionClosedEvent struct {
	Actor     EventActor `json:"actor"`
	RequestID int64      `json:"request_id,omitempty"`
}

func (QuestionClosedEvent) Kind() EventKind { return EventKindQuestionClosed }
func (QuestionClosedEvent) threadEvent()    {}

// Required verifies that QuestionClosedEvent has an actor name.
func (e QuestionClosedEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// QuestionReminderEvent records a deferred reminder on a pending question.
type QuestionReminderEvent struct {
	RemindAt  string `json:"remind_at,omitempty"`
	RequestID int64  `json:"request_id,omitempty"`
}

func (QuestionReminderEvent) Kind() EventKind { return EventKindQuestionReminder }
func (QuestionReminderEvent) threadEvent()    {}

// Required verifies QuestionReminderEvent (the UI falls back to content when remind_at is absent).
func (QuestionReminderEvent) Required() error { return nil }

// AnswerAutomaticEvent marks the message that carries an automatic answer.
type AnswerAutomaticEvent struct {
	RequestID int64 `json:"request_id"`
}

func (AnswerAutomaticEvent) Kind() EventKind { return EventKindAnswerAutomatic }
func (AnswerAutomaticEvent) threadEvent()    {}

// Required verifies that AnswerAutomaticEvent names its card.
func (e AnswerAutomaticEvent) Required() error { return requireRequestID(e.RequestID) }

// AnswerCorrectedEvent marks the message that corrects an automatic answer.
type AnswerCorrectedEvent struct {
	RequestID int64 `json:"request_id"`
}

func (AnswerCorrectedEvent) Kind() EventKind { return EventKindAnswerCorrected }
func (AnswerCorrectedEvent) threadEvent()    {}

// Required verifies that AnswerCorrectedEvent names its card.
func (e AnswerCorrectedEvent) Required() error { return requireRequestID(e.RequestID) }

func requireRequestID(id int64) error {
	if id <= 0 {
		return ErrIncompleteEvent
	}
	return nil
}

// WakeEvent records a wake-up being scheduled, fired, or stopped.
type WakeEvent struct {
	Actor       EventActor `json:"actor"`
	Cadence     string     `json:"cadence,omitempty"`
	Cause       string     `json:"cause,omitempty"`
	DeliveredTo *int       `json:"delivered_to,omitempty"`
	HasNumber   bool       `json:"-"`
	NextFireAt  string     `json:"next_fire_at,omitempty"`
	Number      int        `json:"number,omitempty"`
	Reason      string     `json:"reason,omitempty"`
	Text        string     `json:"text,omitempty"`
	What        WakeWhat   `json:"what,omitempty"`
}

func (WakeEvent) Kind() EventKind { return EventKindWake }
func (WakeEvent) threadEvent()    {}

// Required verifies that WakeEvent has its number and sub-kind fields.
func (e WakeEvent) Required() error {
	// A line that is not one of a wake-up's own (a resume after a usage limit) has
	// no occurrence number, only the cause that says why it was written.
	if !e.HasNumber && strings.TrimSpace(e.Cause) == "" {
		return ErrIncompleteEvent
	}
	switch e.What {
	case WakeWhatSet:
		if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Text) == "" || strings.TrimSpace(e.Cadence) == "" {
			return ErrIncompleteEvent
		}
		return nil
	case WakeWhatStop:
		if strings.TrimSpace(e.Reason) == "" {
			return ErrIncompleteEvent
		}
		return nil
	default:
		if strings.TrimSpace(e.Text) == "" {
			return ErrIncompleteEvent
		}
		return nil
	}
}

// WaitingTurnEvent records messages waiting for a busy session's turn.
type WaitingTurnEvent struct {
	Empty      bool    `json:"-"`
	MessageIDs []int64 `json:"message_ids,omitempty"`
	Session    string  `json:"session,omitempty"`
	SessionID  int64   `json:"session_id,omitempty"`
	Since      string  `json:"since,omitempty"`
}

func (WaitingTurnEvent) Kind() EventKind { return EventKindWaitingTurn }
func (WaitingTurnEvent) threadEvent()    {}

// Required verifies WaitingTurnEvent (an empty payload is allowed and kept as nil).
func (WaitingTurnEvent) Required() error { return nil }

// SecretForHumanEvent records an encrypted secret entrusted for a human.
type SecretForHumanEvent struct {
	Actor       EventActor `json:"actor"`
	ExpiresAt   string     `json:"expires_at,omitempty"`
	HasSecretID bool       `json:"-"`
	Label       string     `json:"label"`
	SecretID    int64      `json:"secret_id"`
	TTLMinutes  int        `json:"ttl_minutes,omitempty"`
}

func (SecretForHumanEvent) Kind() EventKind { return EventKindSecretForHuman }
func (SecretForHumanEvent) threadEvent()    {}

// Required verifies that SecretForHumanEvent carries a secret ID and a label.
func (e SecretForHumanEvent) Required() error {
	if !e.HasSecretID || strings.TrimSpace(e.Label) == "" {
		return ErrIncompleteEvent
	}
	return nil
}
