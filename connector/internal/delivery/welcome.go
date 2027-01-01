// The hook shim reads no token: the service declares the session with the machine's token.

package delivery

import (
	"encoding/json"
	"sync"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/sessionsecrets"
)

var (
	Sources         = []string{"startup", "resume", "clear", "compact", "fork"}
	permissionModes = []string{"default", "plan", "acceptEdits", "auto", "dontAsk", "bypassPermissions"}
	welcomeWaitMu   = 24 * 3600.0
)

type Welcome struct {
	Call      Call
	Machine   contract.Machine
	Deliverer *Deliverer
	// Available even without delivery: with livraison false the Deliverer is nil, but sessions are still declared.
	// Empty: falls back on the Deliverer's tools.
	Tools            []contract.Tool
	ToolState        func(string) string
	Journal          func(string)
	Clock            func() float64
	Root             func(string) string
	Project          func(string) string
	Remote           func(string) string
	Head             func(string) (string, string)
	Merged           func(cwd, branch, sha string) (bool, string, int)
	URL              string
	Binary           string
	PushServed       bool
	LaunchPermission func(tool string) string
	OnDeclaration    func()
	Secrets          *sessionsecrets.Store
	UpdateOnTrial    func() bool

	mu            sync.Mutex
	Stop          *Event
	pending       []*waiting
	modes         map[int64]saidMode
	baselines     map[int64]*sessionBaseline
	baselineByKey map[string]int64
}

func (a *Welcome) tool(name string) contract.Tool {
	for _, o := range a.Tools {
		if o.Name() == name {
			return o
		}
	}
	if a.Deliverer != nil {
		return a.Deliverer.Tools[name]
	}
	return nil
}

type waiting struct {
	sig   contract.Signal
	repo  string
	since float64
}

func NewWelcome(call Call, m contract.Machine, l *Deliverer) *Welcome {
	start := time.Now()
	return &Welcome{
		Call: call, Machine: m, Deliverer: l,
		Root: machine.GitRoot, Remote: machine.PrimaryRemote,
		Head: machine.MainBranchHead, Merged: machine.MainBranchMerged,
		Stop:  NewEvent(),
		Clock: func() float64 { return time.Since(start).Seconds() },
	}
}

func (a *Welcome) journal(m string) {
	if a.Journal != nil {
		a.Journal(m)
	}
}

func (a *Welcome) Record(m string) { a.journal(m) }

func (a *Welcome) toolState(n string) string {
	if a.ToolState == nil {
		return ""
	}
	return a.ToolState(n)
}

func (a *Welcome) onTrial() bool {
	return a.UpdateOnTrial != nil && a.UpdateOnTrial()
}

// Named apart from the Root field: a Go type cannot have a field and a method of the same name.
func (a *Welcome) RootOf(cwd string) string { return a.projectRoot(cwd) }

func (a *Welcome) projectRoot(cwd string) string {
	if a.Project != nil {
		return a.Project(cwd)
	}
	return a.Root(cwd)
}

func (a *Welcome) Do(method, path string, body any, timeout time.Duration, session int64) (json.RawMessage, error) {
	return a.Call(method, path, body, timeout, session)
}

func (a *Welcome) WelcomeSheetPath(sid int64, source string) string {
	return WelcomeSheetPath(sid, source)
}

func (a *Welcome) AgoraAddress() string { return a.URL }

func (a *Welcome) BinaryPath() string { return a.Binary }

func (a *Welcome) ValidateSignal(sig contract.Signal) (contract.Signal, error) {
	return ReadSignal(sig)
}

func (a *Welcome) DelivererOf() contract.DelivererWelcome {
	if a.Deliverer == nil {
		return nil
	}
	return a.Deliverer
}
