package domain

// How a line names the agent it speaks of (#943): the mask of #877 says what a
// reader may read of an agent, and an entry or departure line reads the role of
// the session it names. The role is never stored: it is read here, when the line
// is read.

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"odea/shared/apiv3"
)

// AgentTextMask maps a foreign non-human agent's private handle and raw
// folder-derived name to its public display name for sanitizing system text.
//
// Role and Readable make the same mask say how an entry or departure line names
// an agent (#943): the reader who may read the agent reads its handle qualified
// by its session role, and every other reader reads the public name; a role the
// line already carries is replaced, wherever it stands.
type AgentTextMask struct {
	Handle     string
	Name       string
	PublicName string
	// Role is the role the agent's session gives it now, when it named itself.
	Role string
	// WrittenRoles are roles a line was written with, such as the role an older
	// server put in the line: a reader who may not read the agent must not read
	// one of them either (#943).
	WrittenRoles []string
	// Readable marks a mask built for a reader who may read the agent.
	Readable bool
	// Field is the field of a line's event data this mask is for: the same handle
	// can stand twice through two sessions of one agent, and each field then reads
	// the role of its own session (#943). An empty Field is the text of the line.
	Field string
}

// label is the name a reader who may not read this agent reads instead: the
// public name, never the role its session gave it — a role is free text and can
// name a client or a folder, which is what #877 keeps away from another owner.
func (m AgentTextMask) label() string {
	return strings.TrimSpace(m.PublicName)
}

// roles lists every role this agent may be named by in the text: the one it has
// now and the ones the line was written with, without duplicates.
func (m AgentTextMask) roles() []string {
	out := make([]string, 0, len(m.WrittenRoles)+1)
	seen := make(map[string]struct{}, len(m.WrittenRoles)+1)
	for _, r := range append([]string{m.Role}, m.WrittenRoles...) {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if _, dup := seen[r]; dup {
			continue
		}
		seen[r] = struct{}{}
		out = append(out, r)
	}
	return out
}

// IsEntryLineEvent reports whether an event's line says who came in or went out:
// those lines name the agent, so they answer what the participant list answers.
func IsEntryLineEvent(event string) bool {
	switch strings.ToLower(strings.TrimSpace(event)) {
	case "joined", "invited", "left":
		return true
	default:
		return false
	}
}

// AgentLineMask is the one place that decides how a line names an agent, so a
// line says what the participant list says (#943).
//
// A reader who may read the agent reads its handle qualified by its session role
// (`handle#role`, the address form the interface knows); any other reader reads
// the public name — neither the handle nor the role, which is free text. The role
// is resolved when the line is read, so it follows a session that renamed itself.
func AgentLineMask(handle, rawName, role, publicName string, readable bool) AgentTextMask {
	return AgentTextMask{
		Handle:     strings.TrimSpace(handle),
		Name:       strings.TrimSpace(rawName),
		Role:       strings.TrimSpace(role),
		PublicName: strings.TrimSpace(publicName),
		Readable:   readable,
	}
}

// EntryLineSpeaker is one agent a line names: the field that names it, the agent,
// and the session that field speaks of.
type EntryLineSpeaker struct {
	Field     string // who, invite, by, qui, creator
	AgentID   int64
	SessionID int64
}

// lineAgents is what a line stores of the agents it names: the fields that name
// them, and the agent and session identifiers that go with each.
type lineAgents struct {
	Who              json.RawMessage `json:"who"`
	LegacyInviter    json.RawMessage `json:"qui"`
	Invite           json.RawMessage `json:"invite"`
	Invitee          json.RawMessage `json:"invitee"`
	Participant      json.RawMessage `json:"participant"`
	Removed          json.RawMessage `json:"removed"`
	LegacyRemoved    json.RawMessage `json:"retire"`
	By               json.RawMessage `json:"by"`
	Actor            json.RawMessage `json:"actor"`
	Creator          json.RawMessage `json:"creator"`
	AgentID          json.RawMessage `json:"agent_id"`
	SessionID        json.RawMessage `json:"session_id"`
	ByAgentID        json.RawMessage `json:"by_agent_id"`
	BySessionID      json.RawMessage `json:"by_session_id"`
	CreatorAgentID   json.RawMessage `json:"creator_agent_id"`
	CreatorSessionID json.RawMessage `json:"creator_session_id"`
}

// readLineAgents decodes a stored line. `null` is a line that names nobody;
// anything else but an object is not a line.
func readLineAgents(data []byte) (lineAgents, bool) {
	var line lineAgents
	if _, ok := apiv3.DecodeObject(data, &line); ok {
		return line, true
	}
	var value any
	return line, json.Unmarshal(data, &value) == nil && value == nil
}

// lineActor is the actor a typed line nests under `actor`.
type lineActor struct {
	Name json.RawMessage `json:"name"`
}

func (l lineAgents) actorName() json.RawMessage {
	var actor lineActor
	// A line whose actor is not an object names none.
	apiv3.DecodeObject(l.Actor, &actor)
	return actor.Name
}

// lineSpeakerFields ties each field of a line to the agent and session IDs it
// carries. `who` and `invite` name the one that enters or leaves, `by` and `qui`
// the one that brings it in, `creator` the one a departure hands the thread to.
var lineSpeakerFields = []struct {
	field                    string
	name, agentID, sessionID func(lineAgents) json.RawMessage
}{
	{"who", func(l lineAgents) json.RawMessage { return l.Who }, lineAgents.agent, lineAgents.session},
	{"invite", func(l lineAgents) json.RawMessage { return l.Invite }, lineAgents.agent, lineAgents.session},
	{"invitee", func(l lineAgents) json.RawMessage { return l.Invitee }, lineAgents.agent, lineAgents.session},
	{"participant", func(l lineAgents) json.RawMessage { return l.Participant }, lineAgents.agent, lineAgents.session},
	{"removed", func(l lineAgents) json.RawMessage { return l.Removed }, lineAgents.agent, lineAgents.session},
	{"retire", func(l lineAgents) json.RawMessage { return l.LegacyRemoved }, lineAgents.agent, lineAgents.session},
	{"by", func(l lineAgents) json.RawMessage { return l.By }, lineAgents.byAgent, lineAgents.bySession},
	{"qui", func(l lineAgents) json.RawMessage { return l.LegacyInviter }, lineAgents.byAgent, lineAgents.bySession},
	{"actor.name", lineAgents.actorName, lineAgents.byAgent, lineAgents.bySession},
	{"creator", func(l lineAgents) json.RawMessage { return l.Creator }, lineAgents.creatorAgent, lineAgents.creatorSession},
}

func (l lineAgents) agent() json.RawMessage          { return l.AgentID }
func (l lineAgents) session() json.RawMessage        { return l.SessionID }
func (l lineAgents) byAgent() json.RawMessage        { return l.ByAgentID }
func (l lineAgents) bySession() json.RawMessage      { return l.BySessionID }
func (l lineAgents) creatorAgent() json.RawMessage   { return l.CreatorAgentID }
func (l lineAgents) creatorSession() json.RawMessage { return l.CreatorSessionID }

// servedLineFields are the fields the served typed event reads a stored field as: an
// older row keeps the inviter in `qui`, the guest in `invite` and the one who
// entered in `who`, and the answer serves them as `actor.name`, `invitee` and
// `participant`. A mask for the stored field is also one for the served field, so
// the two names always read the same role (#943, #1163).
var servedLineFields = map[string][]string{
	"qui":    {"actor.name"},
	"by":     {"actor.name"},
	"invite": {"invitee"},
	"who":    {"participant"},
	"retire": {"removed"},
}

// ServedLineFields lists the served fields a stored field of a line is read as.
func ServedLineFields(field string) []string { return servedLineFields[field] }

// lineName reads a field that names an agent: ok is false unless it is a text.
func lineName(raw json.RawMessage) (string, bool) {
	var name *string
	if json.Unmarshal(raw, &name) != nil || name == nil {
		return "", false
	}
	return *name, true
}

// EntryLineSpeakers reads the agents a line names, field by field: an agent is not
// a session, and one session of an agent can invite another session of the same
// agent, so the role is resolved per field, never per agent (#943).
func EntryLineSpeakers(eventData []byte) []EntryLineSpeaker {
	if len(eventData) == 0 {
		return nil
	}
	line, ok := readLineAgents(eventData)
	if !ok {
		return nil
	}
	out := make([]EntryLineSpeaker, 0, 2)
	for _, spec := range lineSpeakerFields {
		if _, named := lineName(spec.name(line)); !named {
			continue
		}
		agentID, ok := eventPositiveID(spec.agentID(line))
		if !ok {
			continue
		}
		speaker := EntryLineSpeaker{Field: spec.field, AgentID: agentID}
		if sessionID, ok := eventPositiveID(spec.sessionID(line)); ok {
			speaker.SessionID = sessionID
		}
		out = append(out, speaker)
	}
	return out
}

func eventPositiveID(raw json.RawMessage) (int64, bool) {
	var v float64
	if json.Unmarshal(raw, &v) != nil || v <= 0 || v != float64(int64(v)) {
		return 0, false
	}
	return int64(v), true
}

// StoredLineRoles reads the session roles a line's event data kept as
// `handle#role`, the form an older server wrote into the address of a line
// (`who`, `qui`, `invite`, `by`, `creator`). Reading them lets a line whose role
// changed since be read again instead of showing the role it was written with
// (#943).
func StoredLineRoles(eventData []byte) map[string]string {
	if len(eventData) == 0 {
		return nil
	}
	line, ok := readLineAgents(eventData)
	if !ok {
		return nil
	}
	out := make(map[string]string)
	// The order is the one of precedence: a later field wins for one handle.
	for _, raw := range []json.RawMessage{line.Who, line.LegacyInviter, line.Invite, line.Invitee, line.Participant, line.Removed, line.LegacyRemoved, line.By, line.actorName(), line.Creator} {
		s, ok := lineName(raw)
		if !ok {
			continue
		}
		s = strings.TrimSpace(s)
		hash := strings.IndexByte(s, '#')
		if hash <= 0 || hash == len(s)-1 {
			continue
		}
		out[s[:hash]] = strings.TrimSpace(s[hash+1:])
	}
	return out
}

// SanitizeSystemText replaces every foreign agent's handle (including an
// optional #session_code suffix) and standalone bare folder-derived name in
// text with its public name. After a handle, the name of a session (#name)
// stays whole: only its code is dropped. A bare name is NEVER replaced when immediately
// followed by '@' (or adjacent to identifier characters), so an homonymous
// owner handle like "agora-claude@bob-pc" is never corrupted.
//
// A mask built for a reader who may read the agent does the opposite work: it
// qualifies the handle with the agent's session role (`handle#role`). Every role
// a masked agent carries is replaced by its public name wherever it stands, which
// also reads the lines written before the role moved to read time (#943).
func SanitizeSystemText(text string, masks []AgentTextMask) string {
	return sanitizeField(text, masks, "")
}

// SanitizeLineField replaces the agents one field of a line's event data names.
// The masks of the field itself win over the masks of the line's text, so a
// handle standing twice reads each time from its own session (#943).
func SanitizeLineField(text string, masks []AgentTextMask, field string) string {
	return sanitizeField(text, masks, field)
}

func sanitizeField(text string, masks []AgentTextMask, field string) string {
	ordered := usableMasks(masks, field)
	if text == "" || len(ordered) == 0 {
		return text
	}
	out := text
	for _, m := range ordered {
		out = applyAgentMask(out, m)
	}
	return out
}

// usableMasks keeps the masks that can change one text and orders them so a
// longer handle is replaced before a shorter one that it starts with. A field
// takes the masks of that field and the masks of the line's text; the text of the
// line takes the masks that name no field.
func usableMasks(masks []AgentTextMask, field string) []AgentTextMask {
	ordered := make([]AgentTextMask, 0, len(masks))
	for _, m := range masks {
		if m.Field != "" && m.Field != field {
			continue
		}
		if m.Readable {
			if strings.TrimSpace(m.Handle) != "" {
				ordered = append(ordered, m)
			}
			continue
		}
		if strings.TrimSpace(m.PublicName) != "" {
			ordered = append(ordered, m)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		if len(ordered[i].Handle) != len(ordered[j].Handle) {
			return len(ordered[i].Handle) > len(ordered[j].Handle)
		}
		return len(ordered[i].Name) > len(ordered[j].Name)
	})
	return ordered
}

// applyAgentMask names one agent the way its mask says: qualified by its role for
// a reader who may read it, by the public name for any other.
func applyAgentMask(text string, m AgentTextMask) string {
	roles := m.roles()
	if m.Readable {
		role := strings.TrimSpace(m.Role)
		out := qualifyHandleWithRole(text, m.Handle, role, roles)
		for _, written := range roles {
			if written != role && strings.Contains(out, written) {
				out = replaceBareAgentName(out, written, role)
			}
		}
		return out
	}
	label := m.label()
	out := text
	if m.Handle != "" && strings.Contains(out, m.Handle) {
		out = replaceHandleWithOptionalCode(out, m.Handle, label, roles)
	}
	if m.Name != "" && m.Name != label && strings.Contains(out, m.Name) {
		out = replaceBareAgentName(out, m.Name, label)
	}
	for _, role := range roles {
		if role != label && strings.Contains(out, role) {
			out = replaceBareAgentName(out, role, label)
		}
	}
	return out
}

// qualifyHandleWithRole writes the handle of an agent followed by its session
// role (`handle#role`) and drops a role the line was written with, so a handle
// never carries two roles.
func qualifyHandleWithRole(text, handle, role string, written []string) string {
	role = strings.TrimSpace(role)
	if handle == "" || role == "" || !strings.Contains(text, handle) {
		return text
	}
	qualified := handle + "#" + role
	var b strings.Builder
	b.Grow(len(text) + len(role))
	i := 0
	for {
		idx := strings.Index(text[i:], handle)
		if idx < 0 {
			b.WriteString(text[i:])
			break
		}
		pos := i + idx
		b.WriteString(text[i:pos])
		end := pos + len(handle)
		if consumed := roleSuffixLen(text[end:], written); consumed > 0 {
			i = end + consumed
		} else {
			i = end
		}
		b.WriteString(qualified)
	}
	return b.String()
}

// roleSuffixLen returns the length of "#<role>" at the start of s when what
// follows '#' is one of roles, else 0.
func roleSuffixLen(s string, roles []string) int {
	if len(s) == 0 || s[0] != '#' {
		return 0
	}
	best := 0
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" || !strings.HasPrefix(s, "#"+role) {
			continue
		}
		if len(role) > best {
			best = len(role)
		}
	}
	if best == 0 {
		return 0
	}
	return 1 + best
}

// replaceHandleWithOptionalCode replaces a handle, drops an optional
// #session_code suffix, and drops a trailing "#role" when it is the agent's own
// role, so a masked line never keeps half an address.
func replaceHandleWithOptionalCode(text, handle, replacement string, roles []string) string {
	var b strings.Builder
	b.Grow(len(text))
	i := 0
	for {
		idx := strings.Index(text[i:], handle)
		if idx < 0 {
			b.WriteString(text[i:])
			break
		}
		pos := i + idx
		b.WriteString(text[i:pos])
		b.WriteString(replacement)
		end := pos + len(handle)
		if end < len(text) && text[end] == '#' {
			if code := sessionCodeSuffixLen(text[end:]); code > 0 {
				end += code
			} else if written := roleSuffixLen(text[end:], roles); written > 0 {
				end += written
			}
		}
		i = end
	}
	return b.String()
}

func replaceBareAgentName(text, name, replacement string) string {
	var b strings.Builder
	b.Grow(len(text))
	i := 0
	for {
		idx := strings.Index(text[i:], name)
		if idx < 0 {
			b.WriteString(text[i:])
			break
		}
		pos := i + idx
		end := pos + len(name)
		prev, _ := utf8.DecodeLastRuneInString(text[:pos])
		next, _ := utf8.DecodeRuneInString(text[end:])
		if !isNameRune(prev) && prev != '@' && !isNameRune(next) && next != '@' {
			b.WriteString(text[i:pos])
			b.WriteString(replacement)
		} else {
			b.WriteString(text[i:end])
		}
		i = end
	}
	return b.String()
}

// sessionCodeLen is the length of a session code.
const sessionCodeLen = 5

// sessionCodeSuffixLen returns the length of the "#code" at the start of s, or
// 0 when what follows "#" is not a code (the name of a session).
func sessionCodeSuffixLen(s string) int {
	end := 1 + sessionCodeLen
	if len(s) < end {
		return 0
	}
	for _, c := range []byte(s[1:end]) {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return 0
		}
	}
	if next, _ := utf8.DecodeRuneInString(s[end:]); isNameRune(next) {
		return 0
	}
	return end
}

// isNameRune reports whether r can be part of a name: a letter (accented or
// not), a digit, '_' or '-'.
func isNameRune(r rune) bool {
	if r == utf8.RuneError {
		return false
	}
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == '_' || r == '-'
}
