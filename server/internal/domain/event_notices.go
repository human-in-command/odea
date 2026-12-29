package domain

import "strings"

type RequestWithdrawnEvent struct {
	Actor     EventActor `json:"actor"`
	Reason    string     `json:"reason,omitempty"`
	RequestID int64      `json:"request_id,omitempty"`
}

func (RequestWithdrawnEvent) Kind() EventKind { return EventKindRequestWithdrawn }
func (RequestWithdrawnEvent) threadEvent()    {}

func (e RequestWithdrawnEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

type QuestionClosedEvent struct {
	Actor              EventActor `json:"actor"`
	RequestID          int64      `json:"request_id,omitempty"`
	UnblockedQuestions []int64    `json:"unblocked_questions,omitempty"`
}

func (QuestionClosedEvent) Kind() EventKind { return EventKindQuestionClosed }
func (QuestionClosedEvent) threadEvent()    {}

func (e QuestionClosedEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

type QuestionReminderEvent struct {
	RemindAt  string `json:"remind_at,omitempty"`
	RequestID int64  `json:"request_id,omitempty"`
}

func (QuestionReminderEvent) Kind() EventKind { return EventKindQuestionReminder }
func (QuestionReminderEvent) threadEvent()    {}

func (QuestionReminderEvent) Required() error { return nil }

type AnswerAutomaticEvent struct {
	RequestID int64 `json:"request_id"`
}

func (AnswerAutomaticEvent) Kind() EventKind { return EventKindAnswerAutomatic }
func (AnswerAutomaticEvent) threadEvent()    {}

func (e AnswerAutomaticEvent) Required() error { return requireRequestID(e.RequestID) }

type AnswerCorrectedEvent struct {
	RequestID int64 `json:"request_id"`
}

func (AnswerCorrectedEvent) Kind() EventKind { return EventKindAnswerCorrected }
func (AnswerCorrectedEvent) threadEvent()    {}

func (e AnswerCorrectedEvent) Required() error { return requireRequestID(e.RequestID) }

func requireRequestID(id int64) error {
	if id <= 0 {
		return ErrIncompleteEvent
	}
	return nil
}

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
