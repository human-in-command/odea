package domain

import (
	"encoding/json"
	"strconv"
	"strings"

	"odea/server/internal/domain/eventlegacy"
)

func decodeRequestWithdrawnEvent(raw json.RawMessage, content, causedBy string) (RequestWithdrawnEvent, error) {
	var r struct {
		Actor     flexActor `json:"actor"`
		AltBy     string    `json:"par"`
		AltReason string    `json:"raison"`
		AltReqID  int64     `json:"demande"`
		AltWho    string    `json:"qui"`
		By        string    `json:"by"`
		Reason    string    `json:"reason"`
		RequestID int64     `json:"request_id"`
		Who       string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return RequestWithdrawnEvent{}, err
		}
	}
	reqID := r.AltReqID
	if reqID == 0 {
		reqID = r.RequestID
	}
	ev := RequestWithdrawnEvent{
		Actor:     resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		Reason:    firstNonEmpty(r.AltReason, r.Reason),
		RequestID: reqID,
	}
	if ev.Actor.Name == "" {
		applyRequestWithdrawnProse(&ev, content)
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func applyRequestWithdrawnProse(ev *RequestWithdrawnEvent, content string) {
	if who, id, reason, ok := eventlegacy.ParseReqWithdrawnGoLine(content); ok {
		ev.Actor.Name = eventlegacy.CleanActor(who)
		if ev.RequestID == 0 {
			if num, err := strconv.ParseInt(id, 10, 64); err == nil {
				ev.RequestID = num
			}
		}
		if ev.Reason == "" {
			ev.Reason = reason
		}
		return
	}
	if id, who, reason, ok := eventlegacy.ParseReqWithdrawnForeignLine(content); ok {
		if ev.RequestID == 0 {
			if num, err := strconv.ParseInt(id, 10, 64); err == nil {
				ev.RequestID = num
			}
		}
		ev.Actor.Name = eventlegacy.CleanActor(who)
		if ev.Reason == "" {
			ev.Reason = reason
		}
	}
}

func decodeQuestionClosedEvent(raw json.RawMessage, content, causedBy string) (QuestionClosedEvent, error) {
	var r struct {
		Actor     flexActor `json:"actor"`
		AltBy     string    `json:"par"`
		AltReqID  int64     `json:"demande"`
		AltWho    string    `json:"qui"`
		By        string    `json:"by"`
		RequestID int64     `json:"request_id"`
		Who       string    `json:"who"`
		Unblocked []int64   `json:"unblocked_questions"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return QuestionClosedEvent{}, err
		}
	}
	reqID := r.AltReqID
	if reqID == 0 {
		reqID = r.RequestID
	}
	ev := QuestionClosedEvent{
		Actor:     resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		RequestID: reqID,

		UnblockedQuestions: r.Unblocked,
	}
	if ev.Actor.Name == "" {
		if id, who, ok := eventlegacy.ParseQuestionClosedLine(content); ok {
			if ev.RequestID == 0 {
				if num, err := strconv.ParseInt(id, 10, 64); err == nil {
					ev.RequestID = num
				}
			}
			ev.Actor.Name = eventlegacy.CleanActor(who)
		}
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func decodeQuestionReminderEvent(raw json.RawMessage) (QuestionReminderEvent, error) {
	var r struct {
		AltReqID  int64  `json:"demande"`
		RemindAt  string `json:"remind_at"`
		RequestID int64  `json:"request_id"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return QuestionReminderEvent{}, err
		}
	}
	reqID := r.RequestID
	if reqID == 0 {
		reqID = r.AltReqID
	}
	return QuestionReminderEvent{RemindAt: r.RemindAt, RequestID: reqID}, nil
}

func decodeAnswerEvent[T ThreadEvent](raw json.RawMessage, ev *T) (ThreadEvent, error) {
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, ev); err != nil {
			return nil, err
		}
	}
	return *ev, (*ev).Required()
}

func parseWakeWhat(raw string, hasReason bool) WakeWhat {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "set", "pose":
		return WakeWhatSet
	case "stop", "stopped", "arret":
		return WakeWhatStop
	case "occurrence":
		return WakeWhatOccurrence
	default:
		if hasReason {
			return WakeWhatStop
		}
		return ""
	}
}

func decodeWakeEvent(raw json.RawMessage, content, causedBy string) (WakeEvent, error) {
	var r struct {
		Actor          flexActor `json:"actor"`
		AltBy          string    `json:"par"`
		AltDeliveredTo *int      `json:"livre_a"`
		AltNextFireAt  string    `json:"prochain"`
		AltNumber      *int      `json:"n"`
		AltReason      string    `json:"raison"`
		AltText        string    `json:"texte"`
		AltWhat        string    `json:"quoi"`
		AltWho         string    `json:"qui"`
		Body           string    `json:"body"`
		By             string    `json:"by"`
		Cadence        string    `json:"cadence"`
		Cause          string    `json:"cause"`
		DeliveredTo    *int      `json:"delivered_to"`
		EmptySeats     []SeatKey `json:"empty_seats"`
		NextFireAt     string    `json:"next_fire_at"`
		Number         *int      `json:"number"`
		Reason         string    `json:"reason"`
		Seats          []SeatKey `json:"seats"`
		Self           bool      `json:"self"`
		Text           string    `json:"text"`
		What           string    `json:"what"`
		Who            string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return WakeEvent{}, err
		}
	}
	numPtr := r.AltNumber
	if numPtr == nil {
		numPtr = r.Number
	}
	deliv := r.DeliveredTo
	if deliv == nil {
		deliv = r.AltDeliveredTo
	}
	reason := firstNonEmpty(r.AltReason, r.Reason)
	ev := WakeEvent{
		Actor:       resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		Cadence:     r.Cadence,
		Cause:       r.Cause,
		DeliveredTo: deliv,
		EmptySeats:  r.EmptySeats,
		NextFireAt:  firstNonEmpty(r.NextFireAt, r.AltNextFireAt),
		Reason:      reason,
		Seats:       r.Seats,
		Self:        r.Self,
		Text:        firstNonEmpty(r.AltText, r.Text, r.Body),
		What:        parseWakeWhat(firstNonEmpty(r.AltWhat, r.What), reason != ""),
	}
	if numPtr != nil {
		ev.Number = *numPtr
		ev.HasNumber = true
	} else {
		fillWakeFromProse(&ev, content)
	}
	if ev.What == "" && ev.Cause == "turn_cut_resume" {
		ev.What = WakeWhatOccurrence
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func fillWakeFromProse(ev *WakeEvent, content string) {
	setNum := func(n string) {
		if num, err := strconv.Atoi(n); err == nil {
			ev.Number = num
			ev.HasNumber = true
		}
	}
	if n, who, text, cadence, ok := eventlegacy.ParseWakeSetLine(content); ok {
		setNum(n)
		if ev.What == "" {
			ev.What = WakeWhatSet
		}
		if ev.Actor.Name == "" {
			ev.Actor.Name = eventlegacy.CleanActor(who)
		}
		if ev.Text == "" {
			ev.Text = text
		}
		if ev.Cadence == "" {
			ev.Cadence = cadence
		}
	} else if n, reason, ok := eventlegacy.ParseWakeStopLine(content); ok {
		setNum(n)
		if ev.What == "" {
			ev.What = WakeWhatStop
		}
		if ev.Reason == "" {
			ev.Reason = reason
		}
	} else if n, who, ok := eventlegacy.ParseWakeWithdrawnLine(content); ok {
		setNum(n)
		if ev.What == "" {
			ev.What = WakeWhatStop
		}
		if ev.Actor.Name == "" && who != "" {
			ev.Actor.Name = eventlegacy.CleanActor(who)
		}
		if ev.Reason == "" {
			ev.Reason = "withdrawn"
		}
	} else if n, text, ok := eventlegacy.ParseWakeOccLine(content); ok {
		setNum(n)
		if ev.Text == "" {
			ev.Text = text
		}
	}
}

func decodeWaitingTurnEvent(raw json.RawMessage) (WaitingTurnEvent, error) {
	if isEmptyJSON(raw) {
		return WaitingTurnEvent{Empty: true}, nil
	}
	var r struct {
		AltMessageIDs []int64 `json:"messages"`
		AltSince      string  `json:"depuis"`
		MessageIDs    []int64 `json:"message_ids"`
		Session       string  `json:"session"`
		SessionID     int64   `json:"session_id"`
		Since         string  `json:"since"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return WaitingTurnEvent{}, err
	}
	ids := r.MessageIDs
	if len(ids) == 0 {
		ids = r.AltMessageIDs
	}
	return WaitingTurnEvent{
		MessageIDs: ids,
		Session:    r.Session,
		SessionID:  r.SessionID,
		Since:      firstNonEmpty(r.Since, r.AltSince),
	}, nil
}

func decodeSecretForHumanEvent(raw json.RawMessage, causedBy string) (SecretForHumanEvent, error) {
	var r struct {
		Actor      flexActor `json:"actor"`
		AltBy      string    `json:"par"`
		AltWho     string    `json:"qui"`
		By         string    `json:"by"`
		ExpiresAt  string    `json:"expires_at"`
		Label      string    `json:"label"`
		SecretID   *int64    `json:"secret_id"`
		TTLMinutes int       `json:"ttl_minutes"`
		Who        string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return SecretForHumanEvent{}, err
		}
	}
	ev := SecretForHumanEvent{
		Actor:      resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		ExpiresAt:  r.ExpiresAt,
		Label:      r.Label,
		TTLMinutes: r.TTLMinutes,
	}
	if r.SecretID != nil {
		ev.SecretID = *r.SecretID
		ev.HasSecretID = true
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}
