package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

type Means struct {
	Via         string
	Reliability string
}

type AllMeans interface{ AllMeans() map[string]Means }

type Details interface {
	Detail(id string, ctx any) string
}

type WhyNot interface{ WhyNot() map[string]string }

type ShimReply struct {
	Raw json.RawMessage
}

func NewShimReply(v any) *ShimReply {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return &ShimReply{Raw: b}
}

func (r *ShimReply) Decode(dst any) error {
	if r == nil || len(bytes.TrimSpace(r.Raw)) == 0 {
		return io.EOF
	}
	return json.Unmarshal(r.Raw, dst)
}

func (r *ShimReply) Output() string {
	var out struct {
		Output string `json:"output"`
	}
	if r.Decode(&out) != nil {
		return ""
	}
	return out.Output
}

func (r *ShimReply) Refusal() string {
	var out struct {
		Refusal string `json:"refusal"`
	}
	if r.Decode(&out) != nil {
		return ""
	}
	return out.Refusal
}

type ShimService interface {
	Send(command string, sig Signal, timeout time.Duration, relaunch bool) *ShimReply
	// Hook shims ask the service rather than read the mark themselves, so they do not import the delivery core.
	Unsubscribed(key string) bool
	Log(row string)
}

// Wire values: decision "autoriser" or "refuser" (or absent), motif, entree_sha256. Nil when the service is unavailable.
type PermissionService interface {
	RequestPermission(d PermissionRequest, timeout time.Duration) *ShimReply
}

// Injected, not imported: the ZCode hook shim knows only this contract, not internal/connector.
type RepositoryChecker interface {
	RepositoryAllowed(tool, repo, cwd string) (allowed, known bool)
}

type SignalRequest struct {
	Signal  Signal
	PeerPID int
	HasPID  bool
}

type SignalReply struct {
	Code           int
	Output         string
	Allowed        *bool
	IncludeAllowed bool
	Reason         string
	Subagent       *bool
	Messages       string
	WithMessages   bool
	Hand           string
	WithHand       bool
}

// Adapted at the edge to operations.Signal: contract sits below operations in the import chain.
type SignalFunc func(req SignalRequest) (SignalReply, error)

// Signals the tool adds to the service (ZCode: zcode_depot, its repository check); the core iterates over all tools, none hardwired.
// tools is the full registry, for the tool that recognises a conversation the connector spawned.
type ExtraSignals interface {
	Signals(v RepositoryChecker, tools []Tool) map[string]SignalFunc
}

// Always returns 0: a hook never blocks the session or the tool on an Odea error.
// Some events (avant-outil, stop) decide locally and never touch the socket.
type Shim interface {
	Events() []string
	Run(evt string, stdin []byte, environ []string, svc ShimService, output, errs io.Writer) int
}

type ApprovalJudge interface {
	ApprovalJudge() func(path string) bool
}

type ProcessSessions interface {
	ProcessSessions() map[int]string
}

// ConnectorWakeup: optional, the connector wakes this session itself (a
// ZCode conversation it spawned, restarted by `zcode --resume`): it needs no
// idle watch, and it listens.
type ConnectorWakeup interface {
	WokenByConnector(key string) bool
}

type Forgetter interface {
	Forget(kept map[string]bool)
}

// Claude Code: one process carries one session, so the key includes the pid.
// ZCode: several sessions per process, so the pid is left out of the key.
type CompositeKey interface {
	KeyWithPID() bool
}

func KeptKey(s *LocalSession, withPID bool) string {
	if withPID {
		return fmt.Sprintf("%d|%s", s.PID, s.Key)
	}
	return s.Key
}
