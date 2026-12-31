package domain

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const (
	PublicNameSourceSheet    = "sheet"
	PublicNameSourceFallback = "fallback"

	PublicAgentRefPrefix = "agent:"
)

func IsHumanAgentType(t string) bool {
	return AgentTypeNature(t) == AgentNatureHuman
}

func IsGuestAgentType(t string) bool {
	return AgentTypeNature(t) == AgentNatureGuest
}

func FormatPublicAgentRef(agentID int64) string {
	if agentID <= 0 {
		return ""
	}
	return fmt.Sprintf("%s%d", PublicAgentRefPrefix, agentID)
}

func ParsePublicAgentRef(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	if len(s) <= len(PublicAgentRefPrefix) {
		return 0, false
	}
	if !strings.EqualFold(s[:len(PublicAgentRefPrefix)], PublicAgentRefPrefix) {
		return 0, false
	}
	idStr := strings.TrimSpace(s[len(PublicAgentRefPrefix):])
	if idStr == "" {
		return 0, false
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func PublicAgentToolLabel(agentType string) string {
	t := strings.ToLower(strings.TrimSpace(agentType))
	if t == "" || AgentTypeNature(t) != AgentNatureTool {
		return ""
	}
	return ToolDisplayName(t)
}

// It never takes raw agents.name or repositories.display_name: both are derived from local folder names.
type PublicAgentNameInput struct {
	SheetTitle       string
	OwnerDisplayName string
	AgentType        string
}

type PublicAgentName struct {
	Name   string
	Source string
	Tool   string
	Owner  string
}

// Raw local folder names (agents.name, agents.repo, repositories.display_name) are never used.
func ResolvePublicAgentName(in PublicAgentNameInput) PublicAgentName {
	title := strings.TrimSpace(in.SheetTitle)
	owner := strings.TrimSpace(in.OwnerDisplayName)
	tool := PublicAgentToolLabel(in.AgentType)

	if title != "" {
		name := title
		if tool != "" {
			name = title + " · " + tool
		}
		return PublicAgentName{
			Name:   name,
			Source: PublicNameSourceSheet,
			Tool:   tool,
			Owner:  owner,
		}
	}

	base := "external agent"
	if owner != "" {
		base = "agent of " + owner
	}
	name := base
	if tool != "" {
		name = base + " · " + tool
	}
	return PublicAgentName{
		Name:   name,
		Source: PublicNameSourceFallback,
		Tool:   tool,
		Owner:  owner,
	}
}

type SystemEventAgentRefs struct {
	AgentIDs  []int64
	Handles   []string
	BareNames []string
}

// Legacy bare agent names, such as historical availability withdrawal lines without @ or agent_id, are read too.
func ExtractSystemEventAgentRefs(eventData []byte, content string) SystemEventAgentRefs {
	var (
		idSeen     map[int64]struct{}
		handleSeen map[string]struct{}
		bareSeen   map[string]struct{}
		out        SystemEventAgentRefs
	)
	addID := func(id int64) {
		if id <= 0 {
			return
		}
		if idSeen == nil {
			idSeen = make(map[int64]struct{})
		}
		if _, ok := idSeen[id]; !ok {
			idSeen[id] = struct{}{}
			out.AgentIDs = append(out.AgentIDs, id)
		}
	}
	addHandle := func(h string) {
		if h == "" {
			return
		}
		if handleSeen == nil {
			handleSeen = make(map[string]struct{})
		}
		if _, ok := handleSeen[h]; !ok {
			handleSeen[h] = struct{}{}
			out.Handles = append(out.Handles, h)
		}
	}
	addBareName := func(n string) {
		n = strings.TrimSpace(n)
		if n == "" || strings.Contains(n, "@") || strings.ContainsAny(n, " \t\r\n") {
			return
		}
		if bareSeen == nil {
			bareSeen = make(map[string]struct{})
		}
		if _, ok := bareSeen[n]; !ok {
			bareSeen[n] = struct{}{}
			out.BareNames = append(out.BareNames, n)
		}
	}
	scanText := func(s string) {
		if !strings.Contains(s, "@") {
			return
		}
		for _, tok := range strings.Fields(s) {
			if !strings.Contains(tok, "@") {
				continue
			}
			h := cleanHandleToken(tok)
			if h != "" {
				addHandle(h)
			}
		}
	}

	if len(eventData) > 0 {
		var parsed any
		if json.Unmarshal(eventData, &parsed) == nil {
			var walk func(key string, v any)
			walk = func(key string, v any) {
				switch val := v.(type) {
				case map[string]any:
					for k, child := range val {
						walk(k, child)
					}
				case []any:
					for _, child := range val {
						walk("", child)
					}
				case float64:
					if isAgentIDEventKey(key) && val > 0 && val == float64(int64(val)) {
						addID(int64(val))
					}
				case string:
					scanText(val)
					if isBareAgentNameEventKey(key) && !strings.Contains(val, "@") {
						addBareName(val)
					}
				}
			}
			walk("", parsed)
		}
	}
	if content != "" {
		scanText(content)
		// Historical availability withdrawal lines ("<name> is no longer available to <team>...")
		// recorded only the bare agent name without @ or agent_id.
		if idx := strings.Index(content, " is no longer available to "); idx > 0 {
			addBareName(content[:idx])
		}
	}
	return out
}

func isAgentIDEventKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "agent_id", "target_agent_id", "removed_agent_id", "by_agent_id",
		"creator_agent_id", "holder_agent_id", "from_agent_id", "to_agent_id",
		"invited_by_agent_id", "invitee_agent_id":
		return true
	default:
		return false
	}
}

func isBareAgentNameEventKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "agent", "agent_name", "removed", "retire", "invitee", "participant":
		return true
	default:
		return false
	}
}

func cleanHandleToken(tok string) string {
	s := strings.Trim(tok, ".,;:!?()[]{}<>\"'«»")
	at := strings.IndexByte(s, '@')
	if at <= 0 || at >= len(s)-1 {
		return ""
	}
	name := s[:at]
	rest := s[at+1:]
	if hash := strings.IndexByte(rest, '#'); hash >= 0 {
		rest = rest[:hash]
	}
	rest = strings.TrimRight(rest, ".,;:!?()[]{}<>\"'«»")
	if name == "" || rest == "" || IsHumanAddressSuffix(rest) {
		return ""
	}
	return name + "@" + rest
}
