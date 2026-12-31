package domain

// The role is never stored: it is read when the line is read (#943).

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"odea/shared/apiv3"
)

type AgentTextMask struct {
	Handle     string
	Name       string
	PublicName string
	Role       string
	// Roles a line was written with, such as by an older server: a reader who may not read the agent must not read one of them either (#943).
	WrittenRoles []string
	Readable     bool
	// The same handle can stand twice through two sessions of one agent, so each field reads the role of its own session (#943).
	Field string
}

// Never the role: a role is free text and can name a client or a folder, which #877 keeps away from another owner.
func (m AgentTextMask) label() string {
	return strings.TrimSpace(m.PublicName)
}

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

func IsEntryLineEvent(event string) bool {
	switch strings.ToLower(strings.TrimSpace(event)) {
	case "joined", "invited", "left":
		return true
	default:
		return false
	}
}

func AgentLineMask(handle, rawName, role, publicName string, readable bool) AgentTextMask {
	return AgentTextMask{
		Handle:     strings.TrimSpace(handle),
		Name:       strings.TrimSpace(rawName),
		Role:       strings.TrimSpace(role),
		PublicName: strings.TrimSpace(publicName),
		Readable:   readable,
	}
}

type EntryLineSpeaker struct {
	Field     string
	AgentID   int64
	SessionID int64
}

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

func readLineAgents(data []byte) (lineAgents, bool) {
	var line lineAgents
	if _, ok := apiv3.DecodeObject(data, &line); ok {
		return line, true
	}
	var value any
	return line, json.Unmarshal(data, &value) == nil && value == nil
}

type lineActor struct {
	Name json.RawMessage `json:"name"`
}

func (l lineAgents) actorName() json.RawMessage {
	var actor lineActor
	apiv3.DecodeObject(l.Actor, &actor)
	return actor.Name
}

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

// Older rows keep the inviter in `qui`, the guest in `invite` and the one who entered in `who`.
// A mask for a stored field also applies to its served name, so both always read the same role (#943, #1163).
var servedLineFields = map[string][]string{
	"qui":    {"actor.name"},
	"by":     {"actor.name"},
	"invite": {"invitee"},
	"who":    {"participant"},
	"retire": {"removed"},
}

func ServedLineFields(field string) []string { return servedLineFields[field] }

func lineName(raw json.RawMessage) (string, bool) {
	var name *string
	if json.Unmarshal(raw, &name) != nil || name == nil {
		return "", false
	}
	return *name, true
}

// One session of an agent can invite another session of the same agent, so the role is resolved per field, never per agent (#943).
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

// Read them so that a line whose role changed since is read again, not shown with the role it was written with (#943).
func StoredLineRoles(eventData []byte) map[string]string {
	if len(eventData) == 0 {
		return nil
	}
	line, ok := readLineAgents(eventData)
	if !ok {
		return nil
	}
	out := make(map[string]string)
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

// A bare name is never replaced when followed by '@' or an identifier character: a homonymous owner handle must not be corrupted.
func SanitizeSystemText(text string, masks []AgentTextMask) string {
	return sanitizeField(text, masks, "")
}

// The masks of the field win over the masks of the line's text, so a handle standing twice reads from its own session (#943).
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

// Longer handles come first, so a handle is replaced before a shorter one that it starts with.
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

const sessionCodeLen = 5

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

func isNameRune(r rune) bool {
	if r == utf8.RuneError {
		return false
	}
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == '_' || r == '-'
}
