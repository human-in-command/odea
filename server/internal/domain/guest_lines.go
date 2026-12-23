package domain

import (
	"encoding/json"
	"strings"

	"odea/shared/apiv3"
)

// What a guest reads in place of a system line.
const (
	GuestLineJoined   = "A participant joined the thread."
	GuestLineLeft     = "A participant left the thread."
	GuestLineClosed   = "Thread closed."
	GuestLineReopened = "Thread reopened."
)

// GuestThreadLine tells what the guest of a gateway reads of a thread message.
// System lines follow a list of what is allowed: one that is not listed here,
// such as a new event, stays hidden.
func GuestThreadLine(kind, event, content string, data json.RawMessage, gw GatewayRecord, otherNames map[string]struct{}) (string, bool) {
	if kind == MessageKindMessage || kind == MessageKindRequest {
		return content, true
	}
	switch event {
	case "closed", "closed_cold", "closed_no_agent", "fermeture", "fermeture_froid":
		return GuestLineClosed, true
	case "reopened", "reouverture":
		return GuestLineReopened, true
	case "invited", "invitation", "joined", "jointure", "removed", "retrait", "left", "depart":
	default:
		return "", false
	}
	var line guestLineData
	// A line without an object says nothing of itself.
	apiv3.DecodeObject(data, &line)
	if line.isGatewayLine() {
		// The guest's own access; never another guest's.
		return content, line.isOwnGatewayLine(gw, otherNames)
	}
	if line.isHandoffLine() {
		return "", false
	}
	switch event {
	case "invited", "invitation":
		// The same event carries alerts and pending invitations: only an
		// invited participant who is in the thread has arrived.
		invited := lineText(line.Invite)
		if invited == "" {
			invited = lineText(line.Invitee)
		}
		waiting, pending, cause := lineText(line.LegacyWaiting), lineText(line.Pending), lineText(line.Cause)
		if invited == "" || lineHas(line.State) ||
			(pending != "" && pending != string(InvitePendingStateAccepted)) ||
			(lineHas(line.Pending) && pending == "") ||
			(waiting != "" && waiting != "acceptee") ||
			(cause != "" && cause != string(InviteCauseRequested) && cause != string(InviteCauseLaunch)) {
			return "", false
		}
		return GuestLineJoined, true
	case "joined", "jointure":
		return GuestLineJoined, true
	default:
		return GuestLineLeft, true
	}
}

// GuestAgentName is the name a guest reads for an agent: the role of its session,
// or its tool. The agent's own name comes from a folder and is never shown.
func GuestAgentName(role, agentType string) string {
	if role = strings.TrimSpace(role); role != "" {
		return role
	}
	if tool := PublicAgentToolLabel(agentType); tool != "" {
		return "Agent · " + tool
	}
	return "Agent"
}

// GuestAuthorName is the name the guest of a gateway reads for an author.
func GuestAuthorName(author ActorIdentity, gw GatewayRecord) string {
	switch {
	case IsHumanAgentType(author.AgentType):
		return author.Name
	case author.AgentID == gw.AgentID:
		return gw.Name
	case IsGuestAgentType(author.AgentType):
		return "Guest"
	default:
		return GuestAgentName(author.SessionRole, author.AgentType)
	}
}

// guestLineData is what the guest view reads of a system line, under the keys
// written today and those of older lines. A value stays raw: whether a key is
// there counts as much as what it says.
type guestLineData struct {
	LegacyBy          json.RawMessage `json:"par"`
	By                json.RawMessage `json:"by"`
	Cause             json.RawMessage `json:"cause"`
	LegacyGateway     json.RawMessage `json:"passerelle"`
	Gateway           json.RawMessage `json:"gateway"`
	GatewayID         json.RawMessage `json:"gateway_id"`
	TargetGatewayID   json.RawMessage `json:"target_gateway_id"`
	LegacyWho         json.RawMessage `json:"qui"`
	Who               json.RawMessage `json:"who"`
	Name              json.RawMessage `json:"name"`
	Invite            json.RawMessage `json:"invite"`
	Invitee           json.RawMessage `json:"invitee"`
	Participant       json.RawMessage `json:"participant"`
	Removed           json.RawMessage `json:"removed"`
	LegacyWaiting     json.RawMessage `json:"attente"`
	Pending           json.RawMessage `json:"pending"`
	State             json.RawMessage `json:"state"`
	Handoff           json.RawMessage `json:"handoff"`
	HandoffID         json.RawMessage `json:"handoff_id"`
	LegacyHandoffID   json.RawMessage `json:"relais_id"`
	LegacySuccessor   json.RawMessage `json:"releve"`
	LegacyPredecessor json.RawMessage `json:"ancienne"`
	Successor         json.RawMessage `json:"successor"`
	Predecessor       json.RawMessage `json:"predecessor"`
}

// lineGateway is the gateway a line nests under `gateway`.
type lineGateway struct {
	GatewayID json.RawMessage `json:"gateway_id"`
}

// lineText is the value when it is a text, else empty.
func lineText(raw json.RawMessage) string {
	var text string
	// A value of another type reads as no text.
	_ = json.Unmarshal(raw, &text)
	return text
}

// lineHas reports whether the line carries the key with a value other than null.
func lineHas(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != "null"
}

func (l guestLineData) isGatewayLine() bool {
	if lineText(l.LegacyBy) == "passerelle" || lineText(l.By) == "gateway" || lineText(l.Cause) == "gateway" {
		return true
	}
	if _, nested := apiv3.DecodeObject(l.Gateway, &lineGateway{}); nested {
		return true
	}
	_, ok := l.gatewayID()
	return ok
}

func (l guestLineData) isOwnGatewayLine(gw GatewayRecord, otherNames map[string]struct{}) bool {
	if id, ok := l.gatewayID(); ok {
		return id == gw.ID
	}
	var nested lineGateway
	if _, ok := apiv3.DecodeObject(l.Gateway, &nested); ok {
		if id, ok := lineID(nested.GatewayID); ok {
			return id == gw.ID
		}
	}
	// Older lines only name the guest.
	for _, raw := range []json.RawMessage{l.LegacyWho, l.Who, l.Name, l.Invitee, l.Participant, l.Removed} {
		if who := lineText(raw); who != "" {
			_, shared := otherNames[who]
			return who == gw.Name && !shared
		}
	}
	return false
}

func (l guestLineData) isHandoffLine() bool {
	if lineText(l.LegacyBy) == "relais" || lineText(l.By) == "handoff" || lineText(l.Cause) == "handoff" {
		return true
	}
	for _, raw := range []json.RawMessage{l.Handoff, l.HandoffID, l.LegacyHandoffID, l.LegacySuccessor, l.LegacyPredecessor, l.Successor, l.Predecessor} {
		if lineHas(raw) {
			return true
		}
	}
	return false
}

// gatewayID reads the first gateway identifier the line holds.
func (l guestLineData) gatewayID() (int64, bool) {
	return lineID(l.LegacyGateway, l.Gateway, l.GatewayID, l.TargetGatewayID)
}

// lineID reads the first number among the values.
func lineID(values ...json.RawMessage) (int64, bool) {
	for _, raw := range values {
		var number *float64
		if json.Unmarshal(raw, &number) == nil && number != nil {
			return int64(*number), true
		}
	}
	return 0, false
}
