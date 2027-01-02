// `agy login --status` (agy 1.6.4): exit 0 when signed in, 1 otherwise; its output is discarded.
package gemini

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

var (
	loggedInStatus = 10 * time.Minute
	cutStatus      = []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute}
	statusTimeout  = 20 * time.Second
)

type connectionCache struct {
	state      string
	since      time.Time
	readAt     time.Time
	inProgress bool
	failures   int
}

func StateOfExit(code int, err error) string {
	switch {
	case err == nil && code == 0:
		return contract.Connected
	case code == 1:
		return contract.Disconnected
	}
	return contract.Unknown
}

func (c *connectionCache) note(state string, now time.Time) {
	c.readAt = now
	switch state {
	case contract.Connected:
		c.state, c.since, c.failures = state, time.Time{}, 0
	case contract.Disconnected:
		if c.state != contract.Disconnected {
			c.since = now
		}
		c.state = state
		if c.failures < len(cutStatus) {
			c.failures++
		}
	}
}

func (c *connectionCache) step() time.Duration {
	if c.state != contract.Disconnected || c.failures == 0 {
		return loggedInStatus
	}
	return cutStatus[min(c.failures, len(cutStatus))-1]
}

func (a *Agent) readLoginStatus() (int, error) {
	bin := a.binary("")
	if bin == "" {
		return -1, errors.New("agy not found")
	}
	if a.loginStatus != nil {
		return a.loginStatus(bin)
	}
	ctx, cancel := context.WithTimeout(context.Background(), statusTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "login", "--status") // output never read
	cmd.Env = machine.StripServerSecrets(os.Environ())
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ctx.Err() == nil {
		return ee.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}

func (a *Agent) readConnectionState() string {
	code, err := a.readLoginStatus()
	return StateOfExit(code, err)
}

func (a *Agent) reread() {
	state := a.readConnectionState()
	a.cxmu.Lock()
	a.cx.note(state, time.Now())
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
	state := contract.ConnectionState{State: a.cx.state, Source: "agy login --status", Pending: -1}
	if state.State == "" {
		state.State = contract.Unknown
	}
	if state.State == contract.Disconnected {
		state.Since, state.Reason = a.cx.since, "agy reports not signed in (\"agy login --status\")"
	}
	return state
}
