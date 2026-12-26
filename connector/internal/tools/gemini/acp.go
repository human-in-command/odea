package gemini

// Holding a Gemini conversation through `agy acp` (Agent Client Protocol,
// line-delimited JSON-RPC 2.0 over stdio).
//
// Why `agy acp` rather than a throwaway `agy -p` process per turn (measured on a
// Linux server, agy 1.5.14):
//   - Under `agy -p` (as under `--input-format stream-json`), a background task
//     started by `run_command` (`WaitMsBeforeAsync`, e.g. a GPU batch) holds the
//     end of the turn and the reading of `stdin` until the task ends: the session
//     stays deaf during the whole background execution.
//   - Under `agy acp --dangerously-skip-permissions`, `session/prompt` hands back
//     control as soon as the model has finished speaking, while keeping the
//     process alive: background tasks (`run_command`), subagents and timers go on
//     in the background, any new `session/prompt` is processed at once, and the
//     `PreToolUse` / `PostInvocation` hooks remain active.
//   - `session/resume` resumes an existing on-disk conversation without loss
//     (`~/.gemini/antigravity-cli/conversations/<id>.db`), including one created
//     earlier by `agy -p`.
//   - `session/update` (`usage_update`) gives the real context fill (`used`) at
//     each step, and the result of `session/prompt` carries the tokens consumed by
//     THIS turn (`inputTokens`, `outputTokens`, `thoughtTokens`,
//     `cachedReadTokens`, `cachedWriteTokens`).
//
// Isolation: one `agy acp` process per conversation, started with its own Odea
// identity (`ODEA_SESSION_ID`, `ODEA_SESSION_CODE`, `ODEA_GEMINI_JOB`). On
// Linux, it runs outside the connector's cgroup in a systemd scope through
// `agora __relais-gemini`: it survives updates and restarts of the connector,
// which re-adopts it at startup (`adopterRelaisACP`).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// acpConfig: what is needed to start or re-adopt an `agy acp` server.
type acpConfig struct {
	Key     string
	Binary  string
	Args    []string
	Folder  string
	Env     []string
	OnUsage func(used int64)
	Clock   func() time.Time
}

// acpPromptUsage: the `usage` returned by `session/prompt` (already a per-turn
// delta, measured on agy 1.5.14: unlike `agy -p`, the counters are not cumulated
// from one ACP prompt to the next).
type acpPromptUsage struct {
	InputTokens       int64 `json:"inputTokens"`
	OutputTokens      int64 `json:"outputTokens"`
	ThoughtTokens     int64 `json:"thoughtTokens"`
	CachedReadTokens  int64 `json:"cachedReadTokens"`
	CachedWriteTokens int64 `json:"cachedWriteTokens"`
}

// acpPromptResponse: the end of a `session/prompt` (or of a re-adopted prompt).
type acpPromptResponse struct {
	StopReason string
	Text       string
	Usage      *acpPromptUsage
	Err        error
}

// acpEngine: the interface of a held `agy acp` server (replaceable in tests).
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

// persistedACPRelay: the identity of a detached relay of `agy acp`, persisted on
// the conversation for re-adoption after a restart of the connector.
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

// acpRelayBanner: the first JSON line written by `zcode.RelayMain`
// (`agora __relais-gemini`) on connection to its Unix socket.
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

// forbiddenOption: the first forbidden option of `args` ("": none).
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

// argsWithoutBypass: the configuration, without the options the connector already
// sets.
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

// ACPCommand: the arguments to start the ACP server of a session.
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
