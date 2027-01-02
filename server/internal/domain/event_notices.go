package domain

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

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
	EmptySeats  []SeatKey  `json:"empty_seats,omitempty"`
	HasNumber   bool       `json:"-"`
	NextFireAt  string     `json:"next_fire_at,omitempty"`
	Number      int        `json:"number,omitempty"`
	Reason      string     `json:"reason,omitempty"`
	Seats       []SeatKey  `json:"seats,omitempty"`
	Self        bool       `json:"self,omitempty"`
	Text        string     `json:"text,omitempty"`
	What        WakeWhat   `json:"what,omitempty"`
}

func (WakeEvent) Kind() EventKind { return EventKindWake }
func (WakeEvent) threadEvent()    {}

type storedWakeTargets struct {
	Seats          []SeatKey `json:"seats,omitempty"`
	Self           bool      `json:"self,omitempty"`
	TargetLineages []int64   `json:"target_lineages,omitempty"`
	What           WakeWhat  `json:"what,omitempty"`
}

func (e storedWakeTargets) reachesLineage(lineageID int64) bool {
	if !e.Self && len(e.Seats) == 0 && len(e.TargetLineages) == 0 {
		return true
	}
	if lineageID <= 0 {
		return false
	}
	return slices.Contains(e.TargetLineages, lineageID)
}

func EncodeStoredWake(wake WakeEvent, targetLineages []int64) (string, []byte, error) {
	if len(targetLineages) == 0 {
		return EncodeEventFields(wake)
	}
	if err := wake.Required(); err != nil {
		return "", nil, err
	}
	raw, err := json.Marshal(struct {
		Actor          EventActor `json:"actor"`
		Cadence        string     `json:"cadence,omitempty"`
		Cause          string     `json:"cause,omitempty"`
		DeliveredTo    *int       `json:"delivered_to,omitempty"`
		EmptySeats     []SeatKey  `json:"empty_seats,omitempty"`
		NextFireAt     string     `json:"next_fire_at,omitempty"`
		Number         int        `json:"number,omitempty"`
		Reason         string     `json:"reason,omitempty"`
		Seats          []SeatKey  `json:"seats,omitempty"`
		Self           bool       `json:"self,omitempty"`
		TargetLineages []int64    `json:"target_lineages,omitempty"`
		Text           string     `json:"text,omitempty"`
		What           WakeWhat   `json:"what,omitempty"`
	}{
		Actor:          wake.Actor,
		Cadence:        wake.Cadence,
		Cause:          wake.Cause,
		DeliveredTo:    wake.DeliveredTo,
		EmptySeats:     wake.EmptySeats,
		NextFireAt:     wake.NextFireAt,
		Number:         wake.Number,
		Reason:         wake.Reason,
		Seats:          wake.Seats,
		Self:           wake.Self,
		TargetLineages: targetLineages,
		Text:           wake.Text,
		What:           wake.What,
	})
	if err != nil {
		return "", nil, fmt.Errorf("marshal wake event: %w", err)
	}
	return string(EventKindWake), raw, nil
}

func WakeReaches(event string, eventData []byte, lineageID int64) bool {
	if event != string(EventKindWake) || len(eventData) == 0 {
		return true
	}
	var e storedWakeTargets
	if json.Unmarshal(eventData, &e) != nil || e.What != WakeWhatOccurrence {
		return true
	}
	return e.reachesLineage(lineageID)
}

func FormatWakeEmptySeatsNote(content string, seats []SeatKey) string {
	if len(seats) == 0 {
		return content
	}
	names := make([]string, len(seats))
	for i, s := range seats {
		names[i] = string(s)
	}
	label := "seat"
	if len(names) > 1 {
		label = "seats"
	}
	return fmt.Sprintf("%s (no one on %s: %s)", content, label, strings.Join(names, ", "))
}

func (e WakeEvent) Required() error {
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

func (WaitingTurnEvent) Required() error { return nil }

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

func (e SecretForHumanEvent) Required() error {
	if !e.HasSecretID || strings.TrimSpace(e.Label) == "" {
		return ErrIncompleteEvent
	}
	return nil
}
