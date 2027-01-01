package cursor

// The connector starts each turn itself, so it knows whether one is running.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

type cursorTokens struct {
	Input          int64  `json:"input"`
	Output         int64  `json:"output"`
	CacheRead      int64  `json:"cache_read"`
	CacheWrite     int64  `json:"cache_write"`
	Turns          int64  `json:"turns"`
	Requests       int64  `json:"requests,omitempty"`
	WithCacheWrite bool   `json:"with_cache_write,omitempty"`
	WithRequests   bool   `json:"with_requests,omitempty"`
	Context        int64  `json:"context,omitempty"`
	ContextAt      string `json:"context_at,omitempty"`
}

// The CLI only gives a turn's usage cumulated over its calls (a cached prefix is read twice), so each token
// entering the context is added to the estimate; the first turn counts all it read, cache included.
// A CLI compaction is not seen: the estimate can overestimate.
func ContextAfterTurn(before int64, u cursorTokens) int64 {
	if before <= 0 {
		return u.Input + u.CacheRead + u.CacheWrite + u.Output
	}
	return before + u.Input + u.CacheWrite + u.Output
}

// usageResult: the `usage` of a turn's result. The CLI writes it in camelCase
// (inputTokens excluding cache, cumulated over the turn); an older version wrote
// it in snake_case.
type usageResult struct {
	InputTokens      *int64 `json:"inputTokens"`
	OutputTokens     *int64 `json:"outputTokens"`
	CacheReadTokens  *int64 `json:"cacheReadTokens"`
	CacheWriteTokens *int64 `json:"cacheWriteTokens"`
	InputTokensS     *int64 `json:"input_tokens"`
	OutputTokensS    *int64 `json:"output_tokens"`
	CacheReadTokensS *int64 `json:"cache_read_tokens"`
	CacheWriteTokenS *int64 `json:"cache_write_tokens"`
}

func val(a, b *int64) (int64, bool) {
	if a != nil {
		return *a, true
	}
	if b != nil {
		return *b, true
	}
	return 0, false
}

func ResultUsage(output string) (cursorTokens, bool) {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for n := len(lines) - 1; n >= 0; n-- {
		l := strings.TrimSpace(lines[n])
		if !strings.HasPrefix(l, "{") || !strings.Contains(l, `"usage"`) {
			continue
		}
		var r struct {
			Type  string       `json:"type"`
			Usage *usageResult `json:"usage"`
		}
		if json.Unmarshal([]byte(l), &r) != nil || r.Type != "result" || r.Usage == nil {
			continue
		}
		u := r.Usage
		var t cursorTokens
		var ok [4]bool
		t.Input, ok[0] = val(u.InputTokens, u.InputTokensS)
		t.Output, ok[1] = val(u.OutputTokens, u.OutputTokensS)
		t.CacheRead, ok[2] = val(u.CacheReadTokens, u.CacheReadTokensS)
		t.CacheWrite, ok[3] = val(u.CacheWriteTokens, u.CacheWriteTokenS)
		t.WithCacheWrite = ok[3]
		if !ok[0] && !ok[1] && !ok[2] && !ok[3] {
			return cursorTokens{}, false
		}
		t.Turns = 1
		return t, true
	}
	return cursorTokens{}, false
}

func findTranscript(cursorFolder, chatID string) string {
	if cursorFolder == "" || chatID == "" || !ConversationRe.MatchString(chatID) {
		return ""
	}
	projectsDir := filepath.Join(cursorFolder, "projects")
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		base := filepath.Join(projectsDir, e.Name(), "agent-transcripts")
		for _, p := range []string{
			filepath.Join(base, chatID, chatID+".jsonl"),
			filepath.Join(base, chatID+".jsonl"),
		} {
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				return p
			}
		}
	}
	return ""
}

// Returns false when missing or unreadable: callers report requests as unknown, never zero.
func countTranscriptRequests(path string) (int64, bool) {
	if path == "" {
		return 0, false
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer func() { _ = f.Close() }()

	r := bufio.NewReader(f)
	var count int64
	for {
		line, err := r.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var entry struct {
				Role string `json:"role"`
			}
			if json.Unmarshal(trimmed, &entry) == nil && entry.Role == "assistant" {
				count++
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return 0, false
		}
	}
	return count, true
}

func (a *Agent) noteTokens(c *conversation, output string) {
	u, ok := ResultUsage(output)
	if !ok {
		return
	}
	convID := a.conversationOf(c)
	a.Mu.Lock()
	folder := a.cursorFolder
	a.Mu.Unlock()
	reqs, found := countTranscriptRequests(findTranscript(folder, convID))

	a.Mu.Lock()
	if c.Tokens == nil {
		c.Tokens = &cursorTokens{}
	}
	c.Tokens.Input += u.Input
	c.Tokens.Output += u.Output
	c.Tokens.CacheRead += u.CacheRead
	c.Tokens.CacheWrite += u.CacheWrite
	if u.WithCacheWrite {
		c.Tokens.WithCacheWrite = true
	}
	c.Tokens.Turns += u.Turns
	if found {
		c.Tokens.Requests = reqs
		c.Tokens.WithRequests = true
	} else {
		c.Tokens.Requests = 0
		c.Tokens.WithRequests = false
	}
	c.Tokens.Context = ContextAfterTurn(c.Tokens.Context, u)
	c.Tokens.ContextAt = nowISO()
	a.Mu.Unlock()
	a.persist()
}

func nowISO() string { return turnspine.NowISO() }

// Each reading first reconciles a re-adopted turn whose end was lost: its answer must not
// say "working" for a dead process.
func (a *Agent) ReadTurnState(s *contract.LocalSession) (bool, bool, error) {
	a.Mu.Lock()
	c := a.Convs[s.Key]
	a.Mu.Unlock()
	if c == nil {
		return false, false, nil
	}
	a.reconcileTurn(c)
	a.Mu.Lock()
	defer a.Mu.Unlock()
	return a.turnBusy(c), true, nil
}

func (a *Agent) ReadTurnStateCondition(s *contract.LocalSession) string {
	return a.followedCondition(s)
}

// A wait for permission does not exist in -p.
func (a *Agent) ReadActivity(s *contract.LocalSession) (contract.Activity, bool, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	c := a.Convs[s.Key]
	if c == nil {
		return contract.Activity{}, false, nil
	}
	if a.turnBusy(c) {
		return contract.Activity{State: contract.ActivityWorking, Detail: "tour", Since: c.TurnSince}, true, nil
	}
	return contract.Activity{State: contract.ActivityIdle, Since: c.TurnEnd}, true, nil
}

func (a *Agent) ReadActivityCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

// When the transcript is missing, WithRequests is false: requests are unknown, never zero.
func (a *Agent) ReadTokens(s *contract.LocalSession) (*contract.Tokens, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	c := a.Convs[s.Key]
	if c == nil || c.Tokens == nil {
		return nil, nil
	}
	t := c.Tokens
	return &contract.Tokens{
		Input:          t.Input,
		Output:         t.Output,
		CacheRead:      t.CacheRead,
		CacheWrite:     t.CacheWrite,
		Requests:       t.Requests,
		WithCacheWrite: t.WithCacheWrite,
		WithRequests:   t.WithRequests,
	}, nil
}

func (a *Agent) ReadTokensCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

// The window is not given here: the gauge takes the catalog's one for the served model. The value is
// CUMULATIVE (the CLI reports cumulated usage, a compaction is not seen: 2.25 M was seen for a 1 M
// window), so it is never compared to a window.
func (a *Agent) ReadContext(s *contract.LocalSession) (*contract.Context, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	c := a.Convs[s.Key]
	if c == nil || c.Tokens == nil || c.Tokens.Context <= 0 {
		return nil, nil
	}
	return &contract.Context{Used: c.Tokens.Context, At: c.Tokens.ContextAt,
		Nature: contract.NatureCumulative}, nil
}

func (a *Agent) ReadContextCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

func (a *Agent) followedCondition(s *contract.LocalSession) string {
	if s == nil {
		return "unreadable session"
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if a.Convs[s.Key] == nil {
		return "conversation not spawned by this connector"
	}
	return ""
}
