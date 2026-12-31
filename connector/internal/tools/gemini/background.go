package gemini

// Antigravity CLI keeps the `session/prompt` request open after the model rests while non-daemon background tasks run:
// delivery (ReadTurnState) may steer at once, but activity (ReadActivity) counts a live non-daemon task as busy.
// Standing daemons (`IsDaemon: true`), MCP servers and schedule timers are not work.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	bgKindNone     = ""
	bgKindCommand  = "command"
	bgKindSubagent = "subagent"
	bgKindTimer    = "timer"
)

type antigravitySourceMetadata struct {
	Tool struct {
		ConversationID string `json:"conversationId"`
		ToolCall       struct {
			Name          string `json:"name"`
			ArgumentsJSON string `json:"argumentsJson"`
		} `json:"toolCall"`
	} `json:"tool"`
}

type runCommandArguments struct {
	IsDaemon bool `json:"IsDaemon"`
}

// The process name may contain spaces or parentheses: fields are parsed after the last `)`.
func parseProcStat(line string) (state string, ppid int, ttyNr int, ok bool) {
	idx := strings.LastIndexByte(line, ')')
	if idx < 0 || idx+1 >= len(line) {
		return "", 0, 0, false
	}
	fields := strings.Fields(line[idx+1:])
	if len(fields) < 5 {
		return "", 0, 0, false
	}
	p, err := strconv.Atoi(fields[1])
	if err != nil {
		return "", 0, 0, false
	}
	tty, err := strconv.Atoi(fields[4])
	if err != nil {
		return "", 0, 0, false
	}
	return fields[0], p, tty, true
}

func parseProcEnviron(raw []byte) (convID, sourceMeta string) {
	for _, entry := range bytes.Split(raw, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		k, v, ok := bytes.Cut(entry, []byte{'='})
		if !ok {
			continue
		}
		switch string(k) {
		case "ANTIGRAVITY_CONVERSATION_ID":
			convID = string(v)
		case "ANTIGRAVITY_SOURCE_METADATA":
			sourceMeta = string(v)
		}
	}
	return convID, sourceMeta
}

// MCP servers (no `ANTIGRAVITY_*` env, no PTY) and standing daemons (`IsDaemon: true`) are excluded.
// `run_command` runs in a PTY and MCP servers over stdio pipes, so with `allowPTYFallback` a child lacking `ANTIGRAVITY_*` metadata counts when it has a controlling PTY.
func hasLiveBackgroundChild(procRoot string, enginePID int, convID string, allowPTYFallback bool) bool {
	if procRoot == "" || enginePID <= 0 {
		return false
	}
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 || pid == enginePID {
			continue
		}
		statBytes, err := os.ReadFile(filepath.Join(procRoot, e.Name(), "stat"))
		if err != nil {
			continue
		}
		state, ppid, ttyNr, ok := parseProcStat(string(statBytes))
		if !ok || ppid != enginePID {
			continue
		}
		if state == "Z" || state == "X" || state == "x" {
			continue
		}
		envBytes, envErr := os.ReadFile(filepath.Join(procRoot, e.Name(), "environ"))
		if envErr == nil {
			envConvID, sourceMeta := parseProcEnviron(envBytes)
			if sourceMeta != "" {
				var meta antigravitySourceMetadata
				if json.Unmarshal([]byte(sourceMeta), &meta) == nil {
					if convID != "" && meta.Tool.ConversationID != "" && meta.Tool.ConversationID != convID {
						continue
					}
					if meta.Tool.ToolCall.Name != "" && meta.Tool.ToolCall.Name != "run_command" {
						continue
					}
					if meta.Tool.ToolCall.ArgumentsJSON != "" {
						var args runCommandArguments
						if json.Unmarshal([]byte(meta.Tool.ToolCall.ArgumentsJSON), &args) == nil && args.IsDaemon {
							continue
						}
					}
					return true
				}
			}
			if envConvID != "" {
				if convID != "" && envConvID != convID {
					continue
				}
				return true
			}
		}
		if allowPTYFallback && ttyNr != 0 {
			return true
		}
	}
	return false
}

func transcriptBackgroundKind(queue string) string {
	ts, _ := parseTranscriptString(queue)
	return ts.bgKind
}

func (a *Agent) enginePIDOf(c *conversation) int {
	if c == nil {
		return 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if c.Terminated || c.acp == nil || !c.acp.Alive() {
		return 0
	}
	if c.ACPRelay != nil && c.ACPRelay.EnginePID > 0 {
		return c.ACPRelay.EnginePID
	}
	if p, ok := c.acp.(interface{ EnginePID() int }); ok {
		return p.EnginePID()
	}
	return 0
}

func (a *Agent) checkBackgroundChild(enginePID int, convID string, allowPTYFallback bool) bool {
	if a.hasBackgroundChild != nil {
		return a.hasBackgroundChild(enginePID, convID, allowPTYFallback)
	}
	if a.goos != "linux" {
		return false
	}
	return hasLiveBackgroundChild("/proc", enginePID, convID, allowPTYFallback)
}

func (a *Agent) hasActiveBackgroundWorkWith(c *conversation, waitsBackground bool, ts transcriptState) bool {
	if c == nil {
		return false
	}
	a.mu.Lock()
	convID := c.Conversation
	terminated := c.Terminated
	acpAlive := c.acp != nil && c.acp.Alive()
	a.mu.Unlock()
	if terminated || !acpAlive {
		return false
	}

	enginePID := a.enginePIDOf(c)
	canInspectProc := a.hasBackgroundChild != nil || (a.goos == "linux" && enginePID > 0)
	if canInspectProc && a.checkBackgroundChild(enginePID, convID, waitsBackground) {
		return true
	}
	if !waitsBackground {
		return false
	}

	kind := ts.bgKind
	switch kind {
	case bgKindTimer:
		return false
	case bgKindSubagent:
		return true
	}
	// If we can inspect the process tree on Linux and found no live non-daemon
	// child process, do not report busy unless an in-process subagent is running.
	if canInspectProc {
		return false
	}
	// On platforms without /proc inspection (or unit tests without a real engine
	// PID), an open ACP session/prompt waiting after PLANNER_RESPONSE indicates a
	// non-daemon background task (timers were filtered out above).
	return true
}
