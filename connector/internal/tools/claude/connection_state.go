// `claude auth status` is read on top of the daemon file: `loggedIn: false` reports a logout even without it (credentials kept in the system keychain).
// `loggedIn: true` does not contradict the daemon file: during an outage only the renewal failed (not measured then).
// Only `loggedIn` and `loginExpiresAt` leave the machine: the output carries the account's e-mail address.
package claude

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/serverenv"
)

var (
	authLoggedIn  = 10 * time.Minute
	authLoggedOut = time.Minute
	authTimeout   = 15 * time.Second
)

type authStatus struct {
	LoggedIn       *bool  `json:"loggedIn"`
	LoginExpiresAt string `json:"loginExpiresAt"`
}

// Exit code ignored: when not logged in, the CLI may exit with an error and still print its JSON.
func ReadAuthStatus(output string) (*authStatus, error) {
	var s authStatus
	if err := json.Unmarshal([]byte(output), &s); err != nil {
		return nil, err
	}
	if s.LoggedIn == nil {
		return nil, errors.New("loggedIn missing")
	}
	return &s, nil
}

func (c *Claude) readAuthStatus() (*authStatus, error) {
	if c.readAuth != nil {
		return c.readAuth()
	}
	bin := c.Binary()
	if bin == "" {
		bin = "claude"
	}
	env := serverenv.StripSecrets(os.Environ())
	if c.root != machine.Expand("~/.claude") {
		env = append(env, "CLAUDE_CONFIG_DIR="+c.root)
	}
	_, out, _, err := c.runCLI([]string{bin, "auth", "status", "--json"}, "", env, authTimeout)
	if err != nil {
		return nil, err
	}
	return ReadAuthStatus(out)
}

func (c *Claude) rereadAuth(now time.Time, cut bool) {
	c.lmu.Lock()
	step := authLoggedIn
	if cut || c.authNotLoggedIn {
		step = authLoggedOut
	}
	if !c.authReadAt.IsZero() && now.Sub(c.authReadAt) < step {
		c.lmu.Unlock()
		return
	}
	c.authReadAt = now
	c.lmu.Unlock()
	s, err := c.readAuthStatus()
	if err != nil {
		return
	}
	var expired time.Time
	if t, err := time.Parse(time.RFC3339, s.LoginExpiresAt); err == nil {
		expired = t
	}
	c.lmu.Lock()
	c.authNotLoggedIn, c.authExpiresAt = !*s.LoggedIn, expired
	c.lmu.Unlock()
}

func (c *Claude) daemonSince() time.Time {
	status := filepath.Join(c.root, "daemon-auth-status.json")
	// A file contradicted by a rewrite of the credentials reports a past outage,
	// not this one.
	if LoginToRedo(filepath.Join(c.root, ".credentials.json"), status) == "" {
		return time.Time{}
	}
	b, err := os.ReadFile(status)
	if err != nil {
		return time.Time{}
	}
	var s struct {
		Status string `json:"status"`
		Since  int64  `json:"since"`
	}
	if json.Unmarshal(b, &s) != nil || s.Status != "auth_required" || s.Since <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(s.Since)
}

func (c *Claude) pendingOnComputer() int {
	c.lmu.Lock()
	keys := make([]string, 0, len(c.launchedList))
	for _, r := range c.launchedList {
		keys = append(keys, r.Key)
	}
	c.lmu.Unlock()
	views, n := map[string]bool{}, 0
	for _, k := range keys {
		if views[k] {
			continue
		}
		views[k] = true
		n += len(pendingMessages(c.pendingFolder(k)))
	}
	return n
}

func (c *Claude) Connection() contract.ConnectionState {
	now := time.Now()
	c.rereadAuth(now, c.logout() != "")
	reason := c.logout()
	c.lmu.Lock()
	e := contract.ConnectionState{State: contract.Connected, ExpiresAt: c.authExpiresAt, Pending: -1,
		Source: "Claude Code files (daemon-auth-status.json, .credentials.json)"}
	since, failed := c.loggedOutSince, c.loginFailedAt
	if c.authNotLoggedIn {
		e.Source = "claude auth status"
	} else if !failed.IsZero() {
		e.Source = "woken job state (~/.claude/jobs/<job>/state.json)"
	}
	c.lmu.Unlock()
	if reason == "" {
		return e
	}
	e.State, e.Reason = contract.Disconnected, reason
	switch d := c.daemonSince(); {
	case !d.IsZero() && (since.IsZero() || d.Before(since)):
		e.Since = d
	case !failed.IsZero() && (since.IsZero() || failed.Before(since)):
		e.Since = failed
	default:
		e.Since = since
	}
	e.Pending = c.pendingOnComputer()
	return e
}
