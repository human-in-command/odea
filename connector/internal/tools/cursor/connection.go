// Login state of cursor-agent. A failure, a timeout or an unreadable output is "unknown", never "logged out". The status command starts Node (up to 15 s): it runs in the background, never in the heartbeat.
// Login: `NO_OPEN_BROWSER=1 cursor-agent login`; of its output only the link leaves the machine (it carries the account's e-mail address).
// Cursor IDE: out of scope, its login is separate.
package cursor

import (
	"bytes"
	"encoding/json"
	"os"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/loginpilot"
	"odea/connector/internal/machine"
)

type cursorStatusResponse struct {
	IsAuthenticated *bool `json:"isAuthenticated"`
	UserInfo        *struct {
		TeamName string          `json:"teamName"`
		Email    string          `json:"email"`
		TeamID   json.RawMessage `json:"teamId"`
		UserID   json.RawMessage `json:"userId"`
	} `json:"userInfo"`
}

var (
	loggedInStatus = 10 * time.Minute
	cutStatus      = []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute}
)

func StatusState(output []byte) string {
	if bytes.Contains(output, []byte("Authentication required")) {
		return contract.Disconnected
	}
	var s cursorStatusResponse
	if !isJSONObject(output) || json.Unmarshal(output, &s) != nil || s.IsAuthenticated == nil {
		return contract.Unknown
	}
	if *s.IsAuthenticated {
		return contract.Connected
	}
	return contract.Disconnected
}

// Without `userInfo`, `status` also answers authenticated when the tokens have expired: `models` is asked.
func statusNeedsProof(output []byte) bool {
	var s struct {
		IsAuthenticated bool                       `json:"isAuthenticated"`
		UserInfo        map[string]json.RawMessage `json:"userInfo"`
	}
	if !isJSONObject(output) || json.Unmarshal(output, &s) != nil || !s.IsAuthenticated {
		return false
	}
	return len(s.UserInfo) == 0
}

// `about --format json` cannot prove a login: it answers a null e-mail, exit 0, offline too.
// "Authentication required" (standard output or error) is a logout; anything else is unknown.
func ModelsState(output []byte) string {
	if bytes.Contains(output, []byte("Authentication required")) {
		return contract.Disconnected
	}
	return contract.Unknown
}

type cxState struct {
	currentState string
	since        time.Time
	readAt       time.Time
	inProgress   bool
	cuts         int
	firstOne     time.Time
}

func (e *cxState) step() time.Duration {
	if e.cuts == 0 {
		return loggedInStatus
	}
	i := min(e.cuts-1, len(cutStatus)-1)
	return cutStatus[i]
}

// "Logged out" is only said on the second read in a row: a single bad read (the CLI updating itself)
// must not raise a card nor make sessions unreachable.
func (e *cxState) noteDown(currentState string, when time.Time) {
	e.readAt = when
	switch currentState {
	case contract.Disconnected:
		e.cuts++
		if e.cuts == 1 {
			e.firstOne = when
		} else if e.currentState != contract.Disconnected {
			e.currentState, e.since = currentState, e.firstOne
		}
	case contract.Connected:
		e.currentState, e.since, e.cuts = currentState, time.Time{}, 0
	}
}

func (a *Agent) readStatus() ([]byte, error) {
	if a.status != nil {
		return a.status()
	}
	bin := a.binary("")
	if bin == "" {
		return nil, ErrMissing
	}
	return output(bin, "status")
}

func (a *Agent) readProof() ([]byte, error) {
	if a.proof != nil {
		return a.proof()
	}
	bin := a.binary("")
	if bin == "" {
		return nil, ErrMissing
	}
	return outputPlain(bin, "models")
}

func (a *Agent) readState() string {
	out, _ := a.readStatus()
	state := StatusState(out)
	if state == contract.Connected && statusNeedsProof(out) {
		proof, _ := a.readProof()
		state = ModelsState(proof)
	}
	return state
}

func (a *Agent) reread() {
	currentState := a.readState()
	a.cxmu.Lock()
	a.cx.noteDown(currentState, time.Now())
	a.cx.inProgress = false
	a.cxmu.Unlock()
}

func (a *Agent) Connection() contract.ConnectionState {
	a.cxmu.Lock()
	defer a.cxmu.Unlock()
	if !a.cx.inProgress && (a.cx.readAt.IsZero() || time.Since(a.cx.readAt) >= a.cx.step()) {
		a.cx.inProgress = true
		go a.reread()
	}
	e := contract.ConnectionState{State: a.cx.currentState, Source: "cursor-agent status", Pending: -1}
	if e.State == "" {
		e.State = contract.Unknown
	}
	if e.State == contract.Disconnected {
		e.Since, e.Reason = a.cx.since, "cursor-agent reports not signed in (\"status\")"
	}
	return e
}

var (
	loginLinkTimeout = 45 * time.Second
	loginTimeout     = 10 * time.Minute
)

// loginHosts: the accepted hosts of the link (Odea checks them too, HOTES).
var loginHosts = []string{"cursor.com"}

func (a *Agent) Reconnect() (contract.Login, error) {
	bin := a.binary("")
	if bin == "" {
		return nil, ErrMissing
	}
	return loginpilot.Start(&a.guard, loginpilot.Spec{
		Name: "cursor-agent login", Argv: []string{bin, "login"},
		Env: append(machine.StripServerSecrets(os.Environ()), "NO_OPEN_BROWSER=1"), Hosts: loginHosts,
		LinkTimeout: loginLinkTimeout, Timeout: loginTimeout,
		Conclude: func(_ string, _ bool) contract.LoginOutcome { return a.concludeLogin() },
	})
}

// concludeLogin: `status` states the outcome (never the login output).
func (a *Agent) concludeLogin() contract.LoginOutcome {
	currentState := a.readState()
	a.cxmu.Lock()
	a.cx.noteDown(currentState, time.Now())
	a.cxmu.Unlock()
	switch currentState {
	case contract.Connected:
		return contract.LoginOutcome{Connected: true, Message: "Cursor is reconnected"}
	case contract.Disconnected:
		return contract.LoginOutcome{Message: "Cursor login did not complete (page not approved in time, or refused): restart reconnection"}
	}
	return contract.LoginOutcome{Message: "Cursor login finished, but \"cursor-agent status\" is not responding"}
}
