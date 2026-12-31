package shim

import (
	"io"
	"os"
	"strings"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/journal"
	"odea/connector/internal/local"
	"odea/connector/internal/state"
)

const RestartWait = 10 * time.Second

func LocalAddress(m contract.Machine) string {
	return local.CommandAddress(m, config.Read().Socket, os.Getenv("HOME"))
}

func bounds(d time.Duration) local.Limits {
	g, _ := grammar.Embedded()
	max := 4 << 20
	if g != nil {
		max = g.Limits.MaxReply
	}
	return local.Limits{MaxReply: max, Timeout: d}
}

func Protocol() int {
	if g, _ := grammar.Embedded(); g != nil {
		return g.Protocol
	}
	return 2
}

type pingRequest struct {
	V       int    `json:"v"`
	Command string `json:"command"`
}

type signalRequest struct {
	V       int    `json:"v"`
	Command string `json:"command"`
	Signal  any    `json:"signal"`
}

// The request uses the older protocol's words when the running service still speaks that protocol.
func send(m contract.Machine, req any, lim local.Limits) (*local.Response, error) {
	return local.SendCompat(m, LocalAddress(m), req, lim)
}

func Ping(m contract.Machine, d time.Duration) *local.Response {
	rep, err := send(m, pingRequest{V: Protocol(), Command: "ping"}, bounds(d))
	if err != nil || rep.Code(1) != 0 || rep.Output() != "pong" {
		return nil
	}
	return rep
}

func AwaitService(m contract.Machine, signal string, timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for {
		if rep := Ping(m, time.Second); rep != nil {
			for _, x := range rep.Strings("signals") {
				if x == signal {
					return true
				}
			}
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// The service does not know the command yet when it was not restarted after an update.
// The text is pinned byte for byte by internal/operations.TestPythonWitnesses/inconnue: a structured field would break it.
func unknown(rep *local.Response) bool {
	return rep.Code(1) == 2 && strings.HasPrefix(rep.Output(), "usage : commande inconnue «")
}

// A contract.Signal is serialized through Signal.View(); an ad hoc signal such as `odea off` is serialized directly.
func SendSignal(m contract.Machine, name string, signal any, timeout time.Duration, relaunch bool) *local.Response {
	req := signalRequest{V: Protocol(), Command: name, Signal: signal}
	for attempt := 1; attempt <= 2; attempt++ {
		rep, err := send(m, req, bounds(timeout))
		if err == nil && !unknown(rep) {
			return rep
		}
		if attempt == 2 || !relaunch {
			return nil
		}
		s := m.Service()
		if config.Read().NoStartup {
			s = nil
		}
		if s == nil || s.Start() != nil {
			return nil
		}
		if !AwaitService(m, name, RestartWait) {
			return nil
		}
	}
	return nil
}

type service struct{ m contract.Machine }

func NewService(m contract.Machine) contract.ShimService { return service{m} }

func (s service) Send(command string, sig contract.Signal, timeout time.Duration, relaunch bool) *contract.ShimReply {
	rep := SendSignal(s.m, command, sig.View(), timeout, relaunch)
	if rep == nil {
		return nil
	}
	return &contract.ShimReply{Raw: rep.Raw()}
}

// No retry: a stopped service relays nothing, and the tool's dialog then stays open.
func (s service) RequestPermission(d contract.PermissionRequest, timeout time.Duration) *contract.ShimReply {
	rep := SendSignal(s.m, contract.SignalPermission, d.View(), timeout, false)
	if rep == nil {
		return nil
	}
	return &contract.ShimReply{Raw: rep.Raw()}
}

// state.Unsubscribed is called directly: importing delivery here would be an import cycle.
func (s service) Unsubscribed(key string) bool { return state.Unsubscribed(key) }

// Written straight to the log file, bypassing the service, which may be stopped.
// A write failure is silent: the hook shim must never block the tool.
func (s service) Log(row string) {
	if c, err := state.Here(); err == nil {
		_ = journal.Append(c.Journal, "odea cale", row)
	}
}

const MaxAncestors = 12

func Ancestors(m contract.Machine, start int, f func(argv []string) (string, bool)) (string, bool) {
	pid := start
	for i := 0; i < MaxAncestors; i++ {
		if pid <= 1 {
			return "", false
		}
		argv, _ := m.CommandLine(pid)
		if r, done := f(argv); done {
			return r, true
		}
		p, err := m.Parent(pid)
		if err != nil {
			return "", false
		}
		pid = p
	}
	return "", false
}

func Say(w io.Writer, row string) { io.WriteString(w, row+"\n") }

func IsASCIIDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

func EnvMap(environ []string) map[string]string {
	out := make(map[string]string, len(environ))
	for _, kv := range environ {
		if name, val, ok := strings.Cut(kv, "="); ok {
			out[name] = val
		}
	}
	return out
}
