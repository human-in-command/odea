package codex

// Hand-written from the 0.167.2 schema (`codex app-server generate-json-schema --experimental`). Experimental: at startup a probe lists the daemon's methods;
// if a RequiredMethods one is missing, delivery falls back to end of turn only.

import (
	"encoding/json"
	"regexp"
	"strings"
)

const (
	QueueAddMethod   = "thread/queue/add"
	SteerMethod      = "turn/steer"
	ReadMethod       = "thread/read"
	TurnsListMethod  = "thread/turns/list"
	InitializeMethod = "initialize"
)

// RequiredMethods: without one of them, no wake-up through the daemon.
var RequiredMethods = []string{QueueAddMethod, SteerMethod, ReadMethod, TurnsListMethod}

const probeMethod = "agora/sonde-des-methodes"

const (
	NotLoadedStatus = "notLoaded"
	IdleStatus      = "idle"
	ActiveStatus    = "active"
	ErrorStatus     = "systemError"
)

const (
	ApprovalFlag = "waitingOnApproval"
	QuestionFlag = "waitingOnUserInput"
)

// JSON-RPC without the `jsonrpc` field: the daemon does not require it (measured).
type Request struct {
	ID     int64  `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params"`
}

type Notification struct {
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

type RPCError struct {
	Code    int64  `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string { return e.Message }

type Message struct {
	ID     *int64          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *RPCError       `json:"error,omitempty"`
}

type ThreadStatus struct {
	Type        string   `json:"type"`
	ActiveFlags []string `json:"activeFlags,omitempty"`
}

func (s ThreadStatus) Waits() (bool, string) {
	for _, f := range s.ActiveFlags {
		switch f {
		case ApprovalFlag:
			return true, "permission"
		case QuestionFlag:
			return true, "question"
		}
	}
	return false, ""
}

type StatusChanged struct {
	ThreadID string       `json:"threadId"`
	Status   ThreadStatus `json:"status"`
}

type ThreadClosed struct {
	ThreadID string `json:"threadId"`
}

type Thread struct {
	ID         string       `json:"id"`
	Cwd        string       `json:"cwd"`
	Model      string       `json:"model"`
	Status     ThreadStatus `json:"status"`
	CliVersion string       `json:"cliVersion"`
	Path       string       `json:"path"`
}

type Turn struct {
	ID     string `json:"id"`
	Status string `json:"status"` // inProgress, completed, interrupted, failed
}

type Input struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func inputText(t string) []Input { return []Input{{Type: "text", Text: t}} }

var methodsRe = regexp.MustCompile("`([A-Za-z0-9_/]+)`")

// nil if the error does not have that shape: the daemon changed, so nothing can be concluded.
func ProbeMethods(e *RPCError) map[string]bool {
	if e == nil {
		return nil
	}
	i := strings.Index(e.Message, "expected one of")
	if i < 0 {
		return nil
	}
	out := map[string]bool{}
	for _, m := range methodsRe.FindAllStringSubmatch(e.Message[i:], -1) {
		out[m[1]] = true
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func MissingOnes(knownOnes map[string]bool) []string {
	var out []string
	for _, m := range RequiredMethods {
		if !knownOnes[m] {
			out = append(out, m)
		}
	}
	return out
}
