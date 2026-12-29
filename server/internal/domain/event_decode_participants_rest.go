package domain

import (
	"encoding/json"
	"strings"

	"odea/server/internal/domain/eventlegacy"
)

func decodeJoinedEvent(raw json.RawMessage, content, causedBy string) (JoinedEvent, error) {
	var r struct {
		rawGatewayFields
		Action      flexInt64      `json:"action"`
		Agent       string         `json:"agent"`
		AgentID     int64          `json:"agent_id"`
		ApprovedBy  int64          `json:"approved_by"`
		Because     string         `json:"because"`
		ByAgentID   int64          `json:"by_agent_id"`
		BySessionID int64          `json:"by_session_id"`
		Cause       string         `json:"cause"`
		Invited     string         `json:"invited"`
		Participant string         `json:"participant"`
		Provider    string         `json:"provider"`
		Reason      string         `json:"reason"`
		Refusals    []ChainRefusal `json:"refusals"`
		Session     string         `json:"session"`
		SessionID   int64          `json:"session_id"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return JoinedEvent{}, err
		}
	}
	if r.AltBy == "passerelle" || r.By == "gateway" || r.Cause == string(JoinCauseGateway) {
		actor, guest, gw := decodeGatewayDetail(r.rawGatewayFields, content, true)
		if guest == "" {
			guest = r.Participant
		}
		ev := JoinedEvent{Actor: actor, Cause: JoinCauseGateway, Gateway: gw, Participant: guest}
		return ev, ev.Required()
	}
	cause := JoinCauseRequested
	if r.By == "launch" || r.AltBy == "lancement" || r.Cause == string(JoinCauseLaunch) {
		cause = JoinCauseLaunch
	}
	participant := firstNonEmpty(r.Participant, r.AltWho)
	if participant == "" && cause == JoinCauseLaunch {
		participant = r.Invited
	}
	if participant == "" {
		participant = firstNonEmpty(r.Who, r.Session, r.Agent)
	}
	if participant == "" {
		if who, ok := eventlegacy.ParseJoinedLine(content); ok {
			participant = eventlegacy.CleanActor(who)
		}
	}
	if participant == "" {
		participant = causedBy
	}
	ev := JoinedEvent{
		Action:      r.Action.Value,
		Actor:       resolveActor(r.Actor, r.By, r.AltBy, r.Who),
		AgentID:     r.AgentID,
		ApprovedBy:  r.ApprovedBy,
		Because:     r.Because,
		ByAgentID:   r.ByAgentID,
		BySessionID: r.BySessionID,
		Cause:       cause,
		History:     r.History.Text,
		Participant: participant,
		Provider:    r.Provider,
		Reason:      r.Reason,
		Refusals:    r.Refusals,
		SessionID:   r.SessionID,
	}
	return ev, ev.Required()
}

func decodeRemovedEvent(raw json.RawMessage, content, causedBy string) (RemovedEvent, error) {
	var r struct {
		rawGatewayFields
		Unblocked   []int64 `json:"unblocked_questions"`
		AltCreator  string  `json:"createur"`
		AltExited   bool    `json:"sortie"`
		AltLeftSelf bool    `json:"quitte"`
		AltOwner    string  `json:"proprietaire"`
		AltReason   string  `json:"raison"`
		AltRemoved  string  `json:"retire"`
		AltTeam     string  `json:"equipe"`
		AltThird    bool    `json:"tiers"`
		AgentID     int64   `json:"agent_id"`
		Auto        bool    `json:"auto"`
		ByAgentID   int64   `json:"by_agent_id"`
		BySessionID int64   `json:"by_session_id"`
		Cause       string  `json:"cause"`
		Creator     string  `json:"creator"`
		CreatorAID  int64   `json:"creator_agent_id"`
		CreatorSID  int64   `json:"creator_session_id"`
		SessionID   int64   `json:"session_id"`
		EndReason   string  `json:"end_reason"`
		Exited      bool    `json:"exited"`
		LeftSelf    bool    `json:"left_self"`
		MandateLift bool    `json:"mandate_lifted"`
		MandatLift  bool    `json:"mandat_leve"`
		Owner       string  `json:"owner"`
		Reason      string  `json:"reason"`
		Removed     string  `json:"removed"`
		Target      string  `json:"target"`
		Team        string  `json:"team"`
		ThirdParty  bool    `json:"third_party"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return RemovedEvent{}, err
		}
	}
	if r.AltBy == "passerelle" || r.By == "gateway" || r.Cause == string(RemoveCauseGateway) {
		actor, guest, gw := decodeGatewayDetail(r.rawGatewayFields, content, false)
		if guest == "" {
			guest = firstNonEmpty(r.Removed, r.AltRemoved)
		}
		ev := RemovedEvent{Actor: actor, Cause: RemoveCauseGateway, Gateway: gw, Removed: guest}
		return ev, ev.Required()
	}
	ev := RemovedEvent{
		UnblockedQuestions: r.Unblocked,
		Actor:              resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		AgentID:            r.AgentID,
		Auto:               r.Auto,
		ByAgentID:          r.ByAgentID,
		BySessionID:        r.BySessionID,
		CreatorAgentID:     r.CreatorAID,
		CreatorSessionID:   r.CreatorSID,
		SessionID:          r.SessionID,
		Cause:              parseRemoveCause(r.Cause, firstNonEmpty(r.AltBy, r.By), r.LeftSelf || r.AltLeftSelf),
		Creator:            firstNonEmpty(r.Creator, r.AltCreator),
		Exited:             r.Exited || r.AltExited,
		LeftSelf:           r.LeftSelf || r.AltLeftSelf,
		MandateLifted:      r.MandateLift || r.MandatLift,
		Owner:              firstNonEmpty(r.AltOwner, r.Owner),
		Reason:             firstNonEmpty(r.AltReason, r.Reason),
		Removed:            firstNonEmpty(r.AltRemoved, r.Removed, r.Target),
		Team:               firstNonEmpty(r.AltTeam, r.Team),
		ThirdParty:         r.ThirdParty || r.AltThird,
	}
	if er := SessionEndReason(strings.TrimSpace(r.EndReason)); er.Valid() {
		ev.EndReason = er
	}
	if ev.Removed == "" {
		applyRemovedProse(&ev, content)
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func applyRemovedProse(ev *RemovedEvent, content string) {
	if who, rem, ok := eventlegacy.ParseRemovedGoLine(content); ok {
		if ev.Actor.Name == "" {
			ev.Actor.Name = eventlegacy.CleanActor(who)
		}
		ev.Removed = eventlegacy.CleanActor(rem)
		return
	}
	if rem, who, ok := eventlegacy.ParseRemovedForeignLine(content); ok {
		ev.Removed = eventlegacy.CleanActor(rem)
		if ev.Actor.Name == "" {
			ev.Actor.Name = eventlegacy.CleanActor(who)
		}
		return
	}
	if rem, ok := eventlegacy.ParseRemovedSysLine(content); ok {
		ev.Removed = eventlegacy.CleanActor(rem)
		if ev.Cause == RemoveCauseRequested {
			ev.Cause = RemoveCauseSystem
		}
	}
}

func parseRemoveCauseTag(raw string) (RemoveCause, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "availability", "disposition":
		return RemoveCauseAvailability, true
	case "team", "equipe":
		return RemoveCauseTeam, true
	case "departure", "organization", "depart":
		return RemoveCauseDeparture, true
	case "system", "systeme":
		return RemoveCauseSystem, true
	case "session_ended", "session_terminee":
		return RemoveCauseSessionEnded, true
	case "muted", "sourdine":
		return RemoveCauseMuted, true
	case "left_self":
		return RemoveCauseLeftSelf, true
	case "requested":
		return RemoveCauseRequested, true
	default:
		return "", false
	}
}

func parseRemoveCause(rawCause, rawBy string, leftSelf bool) RemoveCause {
	if c, ok := parseRemoveCauseTag(rawCause); ok {
		return c
	}
	if c, ok := parseRemoveCauseTag(rawBy); ok {
		return c
	}
	if leftSelf {
		return RemoveCauseLeftSelf
	}
	return RemoveCauseRequested
}

func decodeLeftEvent(raw json.RawMessage, content, causedBy string) (LeftEvent, error) {
	var r struct {
		Actor      flexActor   `json:"actor"`
		AgentID    int64       `json:"agent_id"`
		AltBy      string      `json:"par"`
		AltCreator string      `json:"createur"`
		CreatorAID int64       `json:"creator_agent_id"`
		CreatorSID int64       `json:"creator_session_id"`
		SessionID  int64       `json:"session_id"`
		AltReason  string      `json:"raison"`
		AltWho     flexLeftWho `json:"qui"`
		Auto       bool        `json:"auto"`
		By         string      `json:"by"`
		Creator    string      `json:"creator"`
		MandateLft bool        `json:"mandate_lifted"`
		MandatLft  bool        `json:"mandat_leve"`
		Reason     string      `json:"reason"`
		Unblocked  []int64     `json:"unblocked_questions"`
		Who        string      `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return LeftEvent{}, err
		}
	}
	who := firstNonEmpty(r.AltWho.Name, r.Who)
	ev := LeftEvent{
		Actor:              resolveActor(r.Actor, r.By, r.AltBy, who),
		AgentID:            r.AgentID,
		Auto:               r.Auto,
		CreatorAgentID:     r.CreatorAID,
		CreatorSessionID:   r.CreatorSID,
		SessionID:          r.SessionID,
		Creator:            firstNonEmpty(r.Creator, r.AltCreator),
		MandateLifted:      r.MandateLft || r.MandatLft,
		Reason:             firstNonEmpty(r.AltReason, r.Reason),
		UnblockedQuestions: r.Unblocked,
		Who:                who,
		WhoDetail:          r.AltWho.Detail,
	}
	if !ev.Auto && ev.Who == "" {
		if parsedWho, reason, ok := eventlegacy.ParseLeftLine(content); ok {
			ev.Who = eventlegacy.CleanActor(parsedWho)
			if ev.Reason == "" {
				ev.Reason = reason
			}
		}
	}
	if !ev.Auto && ev.Who == "" {
		ev.Who = causedBy
	}
	if ev.Actor.Name == "" && ev.Who != "" {
		ev.Actor.Name = ev.Who
	}
	return ev, ev.Required()
}

func decodeInvitePendingEvent(raw json.RawMessage) (InvitePendingEvent, error) {
	var ev InvitePendingEvent
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &ev); err != nil {
			return InvitePendingEvent{}, err
		}
	}
	return ev, ev.Required()
}

func decodeInviteApprovedEvent(raw json.RawMessage) (InviteApprovedEvent, error) {
	var r struct {
		Action      string `json:"action"`
		AgentID     int64  `json:"agent_id"`
		AgentName   string `json:"agent_name"`
		Direction   string `json:"direction"`
		InviteID    int64  `json:"invite_id"`
		OwnerName   string `json:"owner_name"`
		OwnerUserID int64  `json:"owner_user_id"`
		Reason      string `json:"reason"`
		TeamName    string `json:"team_name"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return InviteApprovedEvent{}, err
		}
	}
	ev := InviteApprovedEvent{
		ActionRaw:   r.Action,
		AgentID:     r.AgentID,
		AgentName:   r.AgentName,
		Direction:   r.Direction,
		InviteID:    r.InviteID,
		OwnerName:   r.OwnerName,
		OwnerUserID: r.OwnerUserID,
		Reason:      r.Reason,
		TeamName:    r.TeamName,
	}
	if a := InviteApprovalAction(r.Action); a.Valid() {
		ev.Action = a
	}
	return ev, ev.Required()
}

func decodeInviteRefusedEvent(raw json.RawMessage) (InviteRefusedEvent, error) {
	var ev InviteRefusedEvent
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &ev); err != nil {
			return InviteRefusedEvent{}, err
		}
	}
	return ev, ev.Required()
}

func decodeGatewayProposalEvent(raw json.RawMessage) (GatewayProposalEvent, error) {
	var ev GatewayProposalEvent
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &ev); err != nil {
			return GatewayProposalEvent{}, err
		}
	}
	return ev, ev.Required()
}

func decodeGatewayProposalDecidedEvent(raw json.RawMessage) (GatewayProposalDecidedEvent, error) {
	var ev GatewayProposalDecidedEvent
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &ev); err != nil {
			return GatewayProposalDecidedEvent{}, err
		}
	}
	return ev, ev.Required()
}
