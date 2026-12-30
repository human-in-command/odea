package domain

import (
	"encoding/json"
	"strings"

	"odea/shared/apiv3"
)

// GuestThreadEvent is the closed event of a system line a guest reads. The page
// writes the sentence from it; the line's content stays English for programs.
type GuestThreadEvent string

const (
	GuestThreadEventJoined   GuestThreadEvent = "joined"
	GuestThreadEventLeft     GuestThreadEvent = "left"
	GuestThreadEventClosed   GuestThreadEvent = "closed"
	GuestThreadEventReopened GuestThreadEvent = "reopened"
)

func AllGuestThreadEvents() []GuestThreadEvent {
	return []GuestThreadEvent{
		GuestThreadEventJoined,
		GuestThreadEventLeft,
		GuestThreadEventClosed,
		GuestThreadEventReopened,
	}
}

func (e GuestThreadEvent) Valid() bool { return inList(e, AllGuestThreadEvents()) }

// What a guest reads in place of a system line: its English content.
const (
	GuestLineJoined   = "A participant joined the thread."
	GuestLineLeft     = "A participant left the thread."
	GuestLineClosed   = "Thread closed."
	GuestLineReopened = "Thread reopened."
)

// GuestLine is what a guest reads of a thread message: its content, and for a
// system line the event its sentence is written from. An empty Event means the
// content is read as it is.
type GuestLine struct {
	Content string
	Event   GuestThreadEvent
}

// GuestThreadLine tells what the guest of a gateway reads of a thread message.
// System lines follow a list of what is allowed: one that is not listed here,
// such as a new event, stays hidden.
func GuestThreadLine(kind, event, content string, data json.RawMessage, gw GatewayRecord, otherNames map[string]struct{}) (GuestLine, bool) {
	if kind == MessageKindMessage || kind == MessageKindRequest {
		return GuestLine{Content: content}, true
	}
	switch event {
	case "closed", "closed_cold", "closed_no_agent", "fermeture", "fermeture_froid":
		return GuestLine{Content: GuestLineClosed, Event: GuestThreadEventClosed}, true
	case "reopened", "reouverture":
		return GuestLine{Content: GuestLineReopened, Event: GuestThreadEventReopened}, true
	case "invited", "invitation", "joined", "jointure", "removed", "retrait", "left", "depart":
	default:
		return GuestLine{}, false
	}
	var line guestLineData
	// A line without an object says nothing of itself.
	apiv3.DecodeObject(data, &line)
	if line.isGatewayLine() {
		// The guest's own access; never another guest's.
		return GuestLine{Content: content}, line.isOwnGatewayLine(gw, otherNames)
	}
	if line.isHandoffLine() {
		return GuestLine{}, false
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
			return GuestLine{}, false
		}
		return GuestLine{Content: GuestLineJoined, Event: GuestThreadEventJoined}, true
	case "joined", "jointure":
		return GuestLine{Content: GuestLineJoined, Event: GuestThreadEventJoined}, true
	default:
		return GuestLine{Content: GuestLineLeft, Event: GuestThreadEventLeft}, true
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

type lineGateway struct {
	GatewayID json.RawMessage `json:"gateway_id"`
}

func lineText(raw json.RawMessage) string {
	var text string
	// A value of another type reads as no text.
	_ = json.Unmarshal(raw, &text)
	return text
}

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

func (l guestLineData) gatewayID() (int64, bool) {
	return lineID(l.LegacyGateway, l.Gateway, l.GatewayID, l.TargetGatewayID)
}

func lineID(values ...json.RawMessage) (int64, bool) {
	for _, raw := range values {
		var number *float64
		if json.Unmarshal(raw, &number) == nil && number != nil {
			return int64(*number), true
		}
	}
	return 0, false
}
