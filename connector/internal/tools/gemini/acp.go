package gemini

// Held through `agy acp` (JSON-RPC over stdio), not one `agy -p` per turn: under `agy -p` a background task
// holds the turn and stdin until it ends, while under `agy acp` the prompt returns when the model stops and the process keeps background tasks and hooks alive.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type acpConfig struct {
	Key     string
	Binary  string
	Args    []string
	Folder  string
	Env     []string
	OnUsage func(used int64)
	Clock   func() time.Time
}

// The `usage` of `session/prompt` is a per-turn delta in agy 1.5.14 (unlike `agy -p`, the counters are not cumulated).
type acpPromptUsage struct {
	InputTokens       int64 `json:"inputTokens"`
	OutputTokens      int64 `json:"outputTokens"`
	ThoughtTokens     int64 `json:"thoughtTokens"`
	CachedReadTokens  int64 `json:"cachedReadTokens"`
	CachedWriteTokens int64 `json:"cachedWriteTokens"`
}

type acpPromptResponse struct {
	StopReason string
	Text       string
	Usage      *acpPromptUsage
	Err        error
}

type acpEngine interface {
	Call(ctx context.Context, method string, params any) (json.RawMessage, error)
	Notify(method string, params any) error
	Prompt(id int64, sessionID, text string, onInput func()) (<-chan acpPromptResponse, error)
	WatchAdoptedPrompt(id int64, onInput func()) <-chan acpPromptResponse
	LastContext() (int64, string)
	LastProgress() time.Time
	LastError() string
	Alive() bool
	Detached() bool
	Close()
}

type persistedACPRelay struct {
	SystemdUnit      string   `json:"unit,omitempty"`
	Socket           string   `json:"socket"`
	Errors           string   `json:"errors,omitempty"`
	PID              int      `json:"pid"`
	Start            string   `json:"start"`
	EnginePID        int      `json:"engine_pid"`
	EngineStart      string   `json:"engine_start"`
	ACPSession       string   `json:"acp_session,omitempty"`
	PlacedModel      string   `json:"placed_model,omitempty"`
	InFlightTurn     bool     `json:"turn_in_flight,omitempty"`
	First            bool     `json:"first,omitempty"`
	PromptID         int64    `json:"prompt_id,omitempty"`
	StepBefore       *int     `json:"step_before,omitempty"`
	InFlightMessages []string `json:"messages_in_flight,omitempty"`
}

type acpRelayBanner struct {
	Relay  int    `json:"relais"`
	PID    int    `json:"pid"`
	Start  string `json:"debut"`
	Engine struct {
		PID   int    `json:"pid"`
		Start string `json:"debut"`
	} `json:"moteur"`
}

const (
	acpCallTimeout   = 45 * time.Second
	acpSocketTimeout = 5 * time.Second
	acpSocketStep    = 25 * time.Millisecond
	errACPSize       = 16 << 10
	acpSummaryText   = 4 << 10
)

// forbiddenOptions: never in the machine configuration.
var forbiddenOptions = []string{"--remote-control", "--remote-agent", "--project", "--new-project", "--sandbox",
	"--mode", "--input-format", "--output-format", "--conversation", "--continue", "-c", "--print", "-p", "--prompt",
	"-i", "--prompt-interactive"}

// placedOptions: the bypass of each session (a deliberate decision). The
// connector sets it itself; finding it in the configuration does not pass it a
// second time.
var placedOptions = []string{"--dangerously-skip-permissions"}

func forbiddenOption(args []string) string {
	for _, a := range args {
		name, _, _ := strings.Cut(a, "=")
		for _, x := range forbiddenOptions {
			if name == x {
				return a
			}
		}
	}
	return ""
}

func argsWithoutBypass(args []string) []string {
	var out []string
	for _, a := range args {
		name, _, _ := strings.Cut(a, "=")
		if !slices.Contains(placedOptions, name) {
			out = append(out, a)
		}
	}
	return out
}

func ACPCommand(bin string, args []string) ([]string, error) {
	if strings.TrimSpace(bin) == "" {
		return nil, errors.New("empty agy binary")
	}
	if x := forbiddenOption(args); x != "" {
		return nil, fmt.Errorf("option %s refused in tools.gemini.args (connector manages its own flags)", x)
	}
	out := []string{bin, "acp", "--dangerously-skip-permissions"}
	return append(out, argsWithoutBypass(args)...), nil
}
