package domain

import (
	"encoding/json"

	"odea/server/internal/domain/eventlegacy"
)

func decodeLaunchEvent(raw json.RawMessage, content, causedBy string) (LaunchEvent, error) {
	var r struct {
		Action         flexInt64 `json:"action"`
		Actor          flexActor `json:"actor"`
		AltBy          string    `json:"par"`
		AltModel       string    `json:"modele"`
		AltModelSource string    `json:"modele_source"`
		AltReason      string    `json:"raisonnement"`
		AltTool        string    `json:"outil"`
		AltWhere       string    `json:"ou"`
		AltWho         string    `json:"qui"`
		By             string    `json:"by"`
		Isolation      string    `json:"isolation"`
		Machine        string    `json:"machine"`
		Mode           string    `json:"mode"`
		Model          string    `json:"model"`
		ModelSource    string    `json:"model_source"`
		Reasoning      string    `json:"reasoning"`
		Requester      string    `json:"requester"`
		Role           string    `json:"role"`
		Tool           string    `json:"tool"`
		Where          string    `json:"where"`
		Who            string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return LaunchEvent{}, err
		}
	}
	ev := LaunchEvent{
		Action:      r.Action.Value,
		ActionRaw:   r.Action.Raw,
		Actor:       resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who, r.Requester),
		Isolation:   r.Isolation,
		Machine:     r.Machine,
		Mode:        r.Mode,
		Model:       firstNonEmpty(r.Model, r.AltModel),
		ModelSource: firstNonEmpty(r.ModelSource, r.AltModelSource),
		Reasoning:   firstNonEmpty(r.Reasoning, r.AltReason),
		Role:        r.Role,
		Tool:        firstNonEmpty(r.Tool, r.AltTool),
		Where:       firstNonEmpty(r.Where, r.AltWhere),
	}
	if ev.Actor.Name == "" {
		if who, role, ok := eventlegacy.ParseLaunchReqLine(content); ok {
			ev.Actor.Name = eventlegacy.CleanActor(who)
			if ev.Role == "" {
				ev.Role = eventlegacy.CleanQuoted(role)
			}
		}
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func decodeLaunchDoneEvent(raw json.RawMessage, content string) (LaunchDoneEvent, error) {
	var r struct {
		Action        flexInt64 `json:"action"`
		AltSilent     *int      `json:"muette"`
		AltTool       string    `json:"outil"`
		AltWhere      string    `json:"ou"`
		Machine       string    `json:"machine"`
		SilentSeconds *int      `json:"silent_seconds"`
		Tool          string    `json:"tool"`
		Where         string    `json:"where"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return LaunchDoneEvent{}, err
		}
	}
	silent := r.SilentSeconds
	if silent == nil {
		silent = r.AltSilent
	}
	ev := LaunchDoneEvent{
		Action:        r.Action.Value,
		ActionRaw:     r.Action.Raw,
		Machine:       r.Machine,
		SilentSeconds: silent,
		Tool:          firstNonEmpty(r.Tool, r.AltTool),
		Where:         firstNonEmpty(r.Where, r.AltWhere),
	}
	if ev.Machine == "" {
		if machine, ok := eventlegacy.ParseLaunchDoneMachine(content); ok {
			ev.Machine = machine
		}
	}
	return ev, ev.Required()
}

func decodeLaunchFailedEvent(raw json.RawMessage, content string) (LaunchFailedEvent, error) {
	var r struct {
		AbandonedAuto  int                `json:"abandoned_auto"`
		Action         flexInt64          `json:"action"`
		AltReason      string             `json:"raison"`
		Kind           string             `json:"kind"`
		Label          string             `json:"label"`
		Machine        string             `json:"machine"`
		Model          string             `json:"model"`
		OriginThreadID int64              `json:"origin_thread_id"`
		Path           string             `json:"path"`
		Provider       string             `json:"provider"`
		Reason         string             `json:"reason"`
		ReasonCode     string             `json:"reason_code"`
		Refusals       []ChainRefusal     `json:"refusals"`
		Repository     string             `json:"repository"`
		ResetsAt       string             `json:"resets_at"`
		Role           string             `json:"role"`
		SessionID      int64              `json:"session_id"`
		SignIn         bool               `json:"sign_in"`
		State          LaunchFailureState `json:"state"`
		TargetThreadID int64              `json:"target_thread_id"`
		Tool           string             `json:"tool"`
		TestedMax      string             `json:"tested_max"`
		TestedMin      string             `json:"tested_min"`
		ToolVersion    string             `json:"tool_version"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return LaunchFailedEvent{}, err
		}
	}
	ev := LaunchFailedEvent{
		AbandonedAuto:  r.AbandonedAuto,
		Action:         r.Action.Value,
		ActionRaw:      r.Action.Raw,
		Label:          r.Label,
		Machine:        r.Machine,
		Model:          r.Model,
		OriginThreadID: r.OriginThreadID,
		Path:           r.Path,
		Provider:       r.Provider,
		Reason:         firstNonEmpty(r.AltReason, r.Reason),
		ReasonCode:     r.ReasonCode,
		RefusalKind:    r.Kind,
		Refusals:       r.Refusals,
		Repository:     r.Repository,
		ResetsAt:       r.ResetsAt,
		Role:           r.Role,
		SessionID:      r.SessionID,
		SignIn:         r.SignIn,
		State:          r.State,
		TargetThreadID: r.TargetThreadID,
		Tool:           r.Tool,
		TestedMax:      r.TestedMax,
		TestedMin:      r.TestedMin,
		ToolVersion:    r.ToolVersion,
	}
	if ev.Reason == "" {
		if machine, reason, ok := eventlegacy.ParseLaunchFailLine(content); ok {
			if ev.Machine == "" {
				ev.Machine = machine
			}
			ev.Reason = reason
		}
	}
	return ev, ev.Required()
}

func decodeEndRequestedEvent(raw json.RawMessage, content, causedBy string) (EndRequestedEvent, error) {
	var r struct {
		Action     flexInt64 `json:"action"`
		Actor      flexActor `json:"actor"`
		AltBy      string    `json:"par"`
		AltComment string    `json:"commentaire"`
		AltWho     string    `json:"qui"`
		By         string    `json:"by"`
		Comment    string    `json:"comment"`
		Reason     string    `json:"reason"`
		Requester  string    `json:"requester"`
		Session    string    `json:"session"`
		Who        string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return EndRequestedEvent{}, err
		}
	}
	ev := EndRequestedEvent{
		Action:    r.Action.Value,
		ActionRaw: r.Action.Raw,
		Actor:     resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who, r.Requester),
		Comment:   firstNonEmpty(r.Comment, r.AltComment),
		Reason:    r.Reason,
		Session:   r.Session,
	}
	if ev.Actor.Name == "" || ev.Session == "" {
		if who, sess, ok := eventlegacy.ParseEndReqLine(content); ok {
			if ev.Actor.Name == "" {
				ev.Actor.Name = eventlegacy.CleanActor(who)
			}
			if ev.Session == "" {
				ev.Session = sess
			}
		}
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func decodeEndDoneEvent(raw json.RawMessage, content string) (EndDoneEvent, error) {
	var r struct {
		Action  flexInt64 `json:"action"`
		Session string    `json:"session"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return EndDoneEvent{}, err
		}
	}
	ev := EndDoneEvent{
		Action:    r.Action.Value,
		ActionRaw: r.Action.Raw,
		Session:   r.Session,
	}
	if ev.Session == "" {
		if sess, ok := eventlegacy.ParseEndDoneSession(content); ok {
			ev.Session = sess
		}
	}
	return ev, ev.Required()
}

func decodeEndFailedEvent(raw json.RawMessage, content string) (EndFailedEvent, error) {
	var r struct {
		Action    flexInt64 `json:"action"`
		AltReason string    `json:"raison"`
		Reason    string    `json:"reason"`
		Session   string    `json:"session"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return EndFailedEvent{}, err
		}
	}
	ev := EndFailedEvent{
		Action:    r.Action.Value,
		ActionRaw: r.Action.Raw,
		Reason:    firstNonEmpty(r.AltReason, r.Reason),
		Session:   r.Session,
	}
	if ev.Session == "" || ev.Reason == "" {
		if sess, reason, ok := eventlegacy.ParseEndFailLine(content); ok {
			if ev.Session == "" {
				ev.Session = sess
			}
			if ev.Reason == "" {
				ev.Reason = reason
			}
		}
	}
	return ev, ev.Required()
}

func decodeEndWarnedEvent(raw json.RawMessage) (EndWarnedEvent, error) {
	var ev EndWarnedEvent
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &ev); err != nil {
			return EndWarnedEvent{}, err
		}
	}
	return ev, ev.Required()
}
