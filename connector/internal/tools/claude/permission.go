// Claude Code's registry does not say what a waiting session asks for; its transcript does: the last `tool_use` of the main thread without a `tool_result`.
// Known limit: a permission asked by a subagent is in the subagent's transcript; the main thread shows only the "Agent" call, with no command.
// Checked on a request set by an "ask" PreToolUse hook.
package claude

import (
	"encoding/json"
	"os"
	"strings"

	"odea/connector/internal/contract"
)

// Containers (a subagent) stay without a result while their work lasts: never taken for the requested command.
var containers = map[string]bool{"Agent": true, "Task": true}

var readableFields = map[string]string{
	"Bash": "command", "PowerShell": "command",
	"Edit": "file_path", "MultiEdit": "file_path", "Write": "file_path", "Read": "file_path",
	"NotebookEdit": "notebook_path", "WebFetch": "url", "WebSearch": "query",
}

func CallDescription(tool string, entry json.RawMessage) string {
	var fields map[string]json.RawMessage
	if !unmarshalObject(entry, &fields) || len(fields) == 0 {
		return ""
	}
	if k, ok := readableFields[tool]; ok {
		if v, ok := rawString(fields[k]); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	var target any = entry
	if v, ok := decodeAnyWithNumbers(entry); ok {
		target = v
	}
	s, err := compactJSON(target)
	if err != nil {
		return ""
	}
	return s
}

type transcriptContentItem struct {
	Type      flexString      `json:"type"`
	ID        flexString      `json:"id"`
	Name      flexString      `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID flexString      `json:"tool_use_id"`
}

func TranscriptPermission(text string) (tool, description string, ok bool) {
	type call struct {
		id, name string
		entry    json.RawMessage
	}
	var calls []call
	answered := map[string]bool{}
	for _, l := range strings.Split(text, "\n") {
		if !strings.Contains(l, `"tool_use"`) && !strings.Contains(l, `"tool_result"`) {
			continue
		}
		var d transcriptLine
		if !unmarshalObject([]byte(strings.TrimRight(l, "\r")), &d) {
			continue // the first line of a file tail is often cut
		}
		if bool(d.IsSidechain) {
			continue
		}
		var m transcriptMessage
		if !unmarshalObject(d.Message, &m) {
			continue
		}
		t := string(d.Type)
		for _, rawItem := range unmarshalArray(m.Content) {
			var xo transcriptContentItem
			if !unmarshalObject(rawItem, &xo) {
				continue
			}
			switch string(xo.Type) {
			case "tool_use":
				if t == "assistant" {
					calls = append(calls, call{string(xo.ID), string(xo.Name), xo.Input})
				}
			case "tool_result":
				if id := string(xo.ToolUseID); id != "" {
					answered[id] = true
				}
			}
		}
	}
	container := ""
	for i := len(calls) - 1; i >= 0; i-- {
		a := calls[i]
		if a.id == "" || answered[a.id] || a.name == "" {
			continue
		}
		if containers[a.name] {
			if container == "" {
				container = a.name
			}
			continue
		}
		return a.name, CallDescription(a.name, a.entry), true
	}
	if container != "" {
		return container, "", true
	}
	return "", "", false
}

func (c *Claude) requestedPermission(s *contract.LocalSession) (string, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	path := c.transcript(s)
	if path == "" {
		return "", ""
	}
	st, err := os.Stat(path)
	if err != nil {
		return "", ""
	}
	l := c.reading(s)
	key := [2]int64{st.Size(), st.ModTime().UnixNano()}
	if key == l.seenPerm {
		return l.permTool, l.permDescription
	}
	l.permTool, l.permDescription = "", ""
	for _, end := range endTranscript {
		text, err := endOfFile(path, end)
		if err != nil {
			break
		}
		if o, d, ok := TranscriptPermission(text); ok {
			l.permTool, l.permDescription = o, d
			break
		}
		if st.Size() <= end {
			break
		}
	}
	l.seenPerm = key
	return l.permTool, l.permDescription
}
