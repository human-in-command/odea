package domain

import (
	"encoding/json"
	"strconv"

	"odea/server/internal/domain/eventlegacy"
)

func decodeOpenedEvent(raw json.RawMessage, content, causedBy string) (OpenedEvent, error) {
	var r struct {
		Actor      flexActor `json:"actor"`
		AltBy      string    `json:"par"`
		AltLaunch  bool      `json:"lancement"`
		AltOutside bool      `json:"hors"`
		AltType    string    `json:"type"`
		AltWho     string    `json:"qui"`
		AltWith    []string  `json:"avec"`
		By         string    `json:"by"`
		Creator    string    `json:"creator"`
		Launch     bool      `json:"launch"`
		Outside    bool      `json:"outside"`
		ThreadType string    `json:"thread_type"`
		Who        string    `json:"who"`
		With       []string  `json:"with"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return OpenedEvent{}, err
		}
	}
	withList := r.AltWith
	if len(withList) == 0 {
		withList = r.With
	}
	ev := OpenedEvent{
		Actor:      resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who, r.Creator),
		Launch:     r.Launch || r.AltLaunch,
		Outside:    r.Outside || r.AltOutside,
		ThreadType: firstNonEmpty(r.ThreadType, r.AltType),
		With:       withList,
	}
	if ev.Actor.Name == "" {
		if who, launch, outside, rawWith, ok := eventlegacy.ParseOpenedLine(content); ok {
			ev.Actor.Name = eventlegacy.CleanActor(who)
			if launch {
				ev.Launch = true
			}
			if outside {
				ev.Outside = true
			}
			if rawWith != "" && len(ev.With) == 0 {
				ev.With = eventlegacy.SplitCommaList(rawWith)
			}
		}
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func decodeGoalEvent(raw json.RawMessage, content, causedBy string) (GoalEvent, error) {
	var r struct {
		Action     string    `json:"action"`
		Actor      flexActor `json:"actor"`
		AltBy      string    `json:"par"`
		AltConfirm bool      `json:"reconfirme"`
		AltGoal    string    `json:"but"`
		AltOld     string    `json:"ancien"`
		AltWho     string    `json:"qui"`
		By         string    `json:"by"`
		Confirmed  bool      `json:"confirmed"`
		Goal       string    `json:"goal"`
		Old        string    `json:"old"`
		Previous   string    `json:"previous"`
		Who        string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return GoalEvent{}, err
		}
	}
	var action GoalAction
	if cand := GoalAction(r.Action); cand.Valid() {
		action = cand
	}
	ev := GoalEvent{
		Action:    action,
		Actor:     resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		Confirmed: r.Confirmed || r.AltConfirm,
		Goal:      firstNonEmpty(r.AltGoal, r.Goal),
		Previous:  firstNonEmpty(r.AltOld, r.Old, r.Previous),
	}
	if ev.Actor.Name == "" || ev.Goal == "" {
		if who, goal, prev, ok := eventlegacy.ParseGoalLine(content); ok {
			if ev.Actor.Name == "" {
				ev.Actor.Name = eventlegacy.CleanActor(who)
			}
			if ev.Goal == "" {
				ev.Goal = eventlegacy.CleanQuoted(goal)
			}
			if ev.Previous == "" {
				ev.Previous = eventlegacy.CleanQuoted(prev)
			}
		} else if rest, ok := eventlegacy.CutLit(content, "Thread goal set:"); ok && eventlegacy.TrimProse(rest) != "" {
			if ev.Goal == "" {
				ev.Goal = eventlegacy.TrimProse(rest)
			}
		}
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func decodeClosedEvent(raw json.RawMessage, content, causedBy string) (ClosedEvent, error) {
	var r struct {
		Actor        flexActor `json:"actor"`
		AltBy        string    `json:"par"`
		AltByCreator bool      `json:"par_createur"`
		AltCreator   string    `json:"createur"`
		AltUnans     []struct {
			ReqID      int64    `json:"demande"`
			Recipients []string `json:"destinataires"`
		} `json:"sans_reponse"`
		AltWho     string              `json:"qui"`
		By         string              `json:"by"`
		ByCreator  bool                `json:"by_creator"`
		Conclusion string              `json:"conclusion"`
		Creator    string              `json:"creator"`
		Unanswered []UnansweredRequest `json:"unanswered"`
		Who        string              `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return ClosedEvent{}, err
		}
	}
	unans := r.Unanswered
	if len(unans) == 0 && len(r.AltUnans) > 0 {
		unans = make([]UnansweredRequest, len(r.AltUnans))
		for i, u := range r.AltUnans {
			unans[i] = UnansweredRequest{RequestID: u.ReqID, Recipients: u.Recipients}
		}
	}
	ev := ClosedEvent{
		Actor:      resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		ByCreator:  r.ByCreator || r.AltByCreator,
		Conclusion: firstNonEmpty(r.Conclusion),
		Creator:    firstNonEmpty(r.Creator, r.AltCreator),
		Unanswered: unans,
	}
	if ev.Actor.Name == "" || ev.Conclusion == "" {
		applyClosedProse(&ev, content)
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func applyClosedProse(ev *ClosedEvent, content string) {
	if who, concl, ok := eventlegacy.ParseClosedLine(content); ok {
		if ev.Actor.Name == "" {
			ev.Actor.Name = eventlegacy.CleanActor(who)
		}
		if ev.Conclusion == "" {
			ev.Conclusion = concl
		}
		return
	}
	if who, ok := eventlegacy.ParseClosedShortLine(content); ok {
		if ev.Actor.Name == "" {
			ev.Actor.Name = eventlegacy.CleanActor(who)
		}
		return
	}
	if rest, ok := eventlegacy.CutLit(content, "Thread closed:"); ok && eventlegacy.TrimProse(rest) != "" {
		if ev.Conclusion == "" {
			ev.Conclusion = eventlegacy.TrimProse(rest)
		}
	}
}

func decodeClosedColdEvent(raw json.RawMessage, content string) (ClosedColdEvent, error) {
	var r struct {
		AltDays   flexDays `json:"jours"`
		AltThread int64    `json:"fil"`
		Days      flexDays `json:"days"`
		Reason    string   `json:"reason"`
		ThreadID  int64    `json:"thread_id"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return ClosedColdEvent{}, err
		}
	}
	fd := r.AltDays
	if !fd.Set {
		fd = r.Days
	}
	ev := ClosedColdEvent{
		Days:     fd.Days,
		DaysText: fd.Raw,
		HasDays:  fd.Set,
		Reason:   firstNonEmpty(r.Reason),
		ThreadID: r.ThreadID,
	}
	if ev.ThreadID == 0 {
		ev.ThreadID = r.AltThread
	}
	if !ev.HasDays {
		if digits, ok := eventlegacy.ParseClosedColdDays(content); ok {
			if n, err := strconv.Atoi(digits); err == nil {
				ev.Days = n
				ev.HasDays = true
			}
		}
	}
	return ev, ev.Required()
}

func decodeClosedNoAgentEvent(raw json.RawMessage) (ClosedNoAgentEvent, error) {
	var r ClosedNoAgentEvent
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return ClosedNoAgentEvent{}, err
		}
	}
	if r.Wakeups == nil {
		r.Wakeups = []CancelledWakeupItem{}
	}
	return r, r.Required()
}

func decodeReopenedEvent(raw json.RawMessage, content, causedBy string) (ReopenedEvent, error) {
	var r struct {
		Actor     flexActor `json:"actor"`
		AltBy     string    `json:"par"`
		AltReason string    `json:"motif"`
		AltWho    string    `json:"qui"`
		By        string    `json:"by"`
		Reason    string    `json:"reason"`
		Who       string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return ReopenedEvent{}, err
		}
	}
	ev := ReopenedEvent{
		Actor:  resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		Reason: firstNonEmpty(r.AltReason, r.Reason),
	}
	if ev.Actor.Name == "" || ev.Reason == "" {
		if who, reason, ok := eventlegacy.ParseReopenedLine(content); ok {
			if ev.Actor.Name == "" {
				ev.Actor.Name = eventlegacy.CleanActor(who)
			}
			if ev.Reason == "" {
				ev.Reason = reason
			}
		}
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func decodeRenamedEvent(raw json.RawMessage, content, causedBy string) (RenamedEvent, error) {
	var r struct {
		Access    string    `json:"access"`
		Actor     flexActor `json:"actor"`
		AltAccess string    `json:"acces"`
		AltBy     string    `json:"par"`
		AltNew    string    `json:"nouveau"`
		AltOld    string    `json:"ancien"`
		AltWho    string    `json:"qui"`
		By        string    `json:"by"`
		New       string    `json:"new"`
		Old       string    `json:"old"`
		Role      string    `json:"role"`
		Session   string    `json:"session"`
		Who       string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return RenamedEvent{}, err
		}
	}
	ev := RenamedEvent{
		Actor:     resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		HasAccess: r.AltAccess != "" || r.Access != "",
		New:       firstNonEmpty(r.AltNew, r.New),
		Old:       firstNonEmpty(r.AltOld, r.Old),
		Role:      firstNonEmpty(r.Role),
		Session:   firstNonEmpty(r.Session),
	}
	if ev.Actor.Name == "" || (ev.Session == "" && (ev.Old == "" || ev.New == "")) {
		applyRenamedProse(&ev, content)
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func applyRenamedProse(ev *RenamedEvent, content string) {
	if who, oldT, newT, ok := eventlegacy.ParseRenamedThreadLine(content); ok {
		if ev.Actor.Name == "" {
			ev.Actor.Name = eventlegacy.CleanActor(who)
		}
		if ev.Old == "" {
			ev.Old = eventlegacy.CleanQuoted(oldT)
		}
		if ev.New == "" {
			ev.New = eventlegacy.CleanQuoted(newT)
		}
		return
	}
	if sess, role, who, ok := eventlegacy.ParseRenamedSessionLine(content); ok {
		if ev.Session == "" {
			ev.Session = sess
		}
		if ev.Role == "" {
			ev.Role = eventlegacy.CleanQuoted(role)
		}
		if ev.Actor.Name == "" {
			ev.Actor.Name = eventlegacy.CleanActor(who)
		}
	}
}

func decodeMandateEvent(raw json.RawMessage, content, causedBy string) (MandateEvent, error) {
	var r struct {
		Actor           flexActor `json:"actor"`
		AltBy           string    `json:"par"`
		AltHumanSpokeAt string    `json:"human_a_parle"`
		AltLine         string    `json:"ligne"`
		AltWho          string    `json:"qui"`
		By              string    `json:"by"`
		Holder          string    `json:"holder"`
		HumanSpokeAt    string    `json:"human_spoke_at"`
		Line            string    `json:"line"`
		Who             string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return MandateEvent{}, err
		}
	}
	ev := MandateEvent{
		Actor:        resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who, r.Holder),
		HumanSpokeAt: firstNonEmpty(r.HumanSpokeAt, r.AltHumanSpokeAt),
		Line:         firstNonEmpty(r.Line, r.AltLine),
	}
	if ev.Actor.Name == "" {
		if who, ok := eventlegacy.ParseMandateLine(content); ok {
			ev.Actor.Name = eventlegacy.CleanActor(who)
		}
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func decodeAccessChangedEvent(raw json.RawMessage, causedBy string) (AccessChangedEvent, error) {
	var rawFields struct {
		Actor flexActor `json:"actor"`
		From  string    `json:"from"`
		To    string    `json:"to"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &rawFields); err != nil {
			return AccessChangedEvent{}, err
		}
	}
	event := AccessChangedEvent{
		Actor: resolveActor(rawFields.Actor, "", ""),
		From:  ThreadAccess(rawFields.From),
		To:    ThreadAccess(rawFields.To),
	}
	applyCausedBy(&event.Actor, causedBy)
	return event, event.Required()
}
