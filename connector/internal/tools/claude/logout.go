// A logged-out machine loses no message: messages stay queued, and a wake-up that hits the login does not take them off the queue.
// Logged out (the daemon says so, connection.go, or a wake-up hit the login), the watch does not wake: the outage is not counted, and the session is not detached.
// A stale daemon file is guarded by one trial wake-up per logoutProbe, all conversations together: if it fails, nothing is lost.
package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"odea/connector/internal/contract"
)

// wakeLoginTimeout: measured "blocked" 3 s after the job is created.
var (
	logoutProbe      = 10 * time.Minute
	wakeLoginTimeout = 15 * time.Second
	wakeLoginStep    = 500 * time.Millisecond
)

const LoggedOutReason = "Claude signed out on this machine"

// Measured forms of a login stop: `detail` "Login reached its time limit", `needs` "login required — run /login · …".
func LogoutSign(s string) bool {
	return contract.HasFailureSign(Tool, contract.MarkSignedOut, s)
}

func (c *Claude) logout() string {
	ident := filepath.Join(c.root, ".credentials.json")
	reason := ""
	// The daemon file only counts if the credentials are on disk: without them
	// (system keychain), nothing would contradict it after a login (it is never
	// reset, measured).
	if _, err := os.Stat(ident); err == nil &&
		LoginToRedo(ident, filepath.Join(c.root, "daemon-auth-status.json")) != "" {
		reason = LoggedOutReason + " (daemon requests claude login)"
	}
	var modTime time.Time
	if st, err := os.Stat(ident); err == nil {
		modTime = st.ModTime()
	}
	c.lmu.Lock()
	defer c.lmu.Unlock()
	if reason == "" && c.authNotLoggedIn {
		// `claude auth status` says "not logged in" (connection_state.go): credentials in the keychain, for instance.
		reason = LoggedOutReason + " (claude auth status: not signed in)"
	}
	if !c.loginFailedAt.IsZero() {
		if modTime.After(c.loginFailedAt) {
			c.loginFailedAt = time.Time{}
		} else if reason == "" {
			reason = LoggedOutReason + " (wake-up blocked on \"Login reached its time limit\" at " +
				c.loginFailedAt.Format("15:04") + ")"
		}
	}
	switch {
	case reason == "" && !c.loggedOutSince.IsZero():
		c.loggedOutSince = time.Time{}
		c.journal("Claude connection restored on this machine: wake-ups resuming")
	case reason != "" && c.loggedOutSince.IsZero():
		c.loggedOutSince = time.Now()
		c.probedAt = c.loggedOutSince
		c.journal("%s: messages stay on this machine until connection returns", reason)
	}
	return reason
}

// One trial wake-up per logoutProbe for the whole machine. Lmu not held.
func (c *Claude) probeAnyway(now time.Time) bool {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	if now.Sub(c.probedAt) < logoutProbe {
		return false
	}
	c.probedAt = now
	return true
}

// Logged out until the next rewrite of the credentials. Lmu not held.
func (c *Claude) noteFailedLogin() {
	c.lmu.Lock()
	c.loginFailedAt = time.Now()
	c.lmu.Unlock()
}

// Neither a failure nor a waiting-without-attempt runs: the polling reports no outage during the logout,
// nor right after its return.
func (c *Claude) holdForLogout(r *launchedConversation, reason string, now time.Time) {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	r.wakeReason, r.failingSince, r.seenSince = reason, time.Time{}, now
}

// A state from before the wake-up (file not rewritten since) does not count; a turn that moves forward closes the wait.
func (c *Claude) jobBlockedOnLogin(job string, since time.Time) string {
	return c.jobBlockedOnLoginUntil(job, since, nil)
}

func readJobLoginState(path string, since time.Time) (detail string, done bool) {
	st, err := os.Stat(path)
	if err != nil || st.ModTime().Before(since) {
		return "", false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	var e struct {
		State  string `json:"state"`
		Detail string `json:"detail"`
		Needs  string `json:"needs"`
	}
	if json.Unmarshal(b, &e) != nil {
		return "", false
	}
	if e.State == "blocked" && (LogoutSign(e.Detail) || LogoutSign(e.Needs)) {
		if e.Detail != "" {
			return e.Detail, true
		}
		return e.Needs, true
	}
	if e.State == "done" || e.State == "blocked" || (e.State == "working" && e.Detail != "") {
		return "", true
	}
	return "", false
}

func (c *Claude) jobBlockedOnLoginUntil(job string, since time.Time, stop <-chan struct{}) string {
	path := filepath.Join(c.root, "jobs", job, "state.json")
	timeout, step := wakeLoginTimeout, wakeLoginStep
	end := time.Now().Add(timeout)
	// The file clock is coarse (Linux: a few ms behind time.Now): a one second
	// margin; the state of a previous wake-up is minutes old.
	since = since.Add(-time.Second)
	for {
		if detail, done := readJobLoginState(path, since); done {
			return detail
		}
		if !time.Now().Before(end) {
			return ""
		}
		timer := time.NewTimer(step)
		select {
		case <-stop:
			timer.Stop()
			return ""
		case <-timer.C:
		}
	}
}

// Not a wake-up failure: no -p fallback (it would hit the same wall), no failure streak (the outage would detach
// the session).
func (c *Claude) wakeBlockedOnLogin(r *launchedConversation, detail string) {
	e, a := c.inProgressFolder(r.Key), c.pendingFolder(r.Key)
	_ = os.MkdirAll(a, 0o700)
	for _, f := range files(e) {
		if identFromName(filepath.Base(f)) != "" {
			_ = move(f, filepath.Join(a, filepath.Base(f)))
		}
	}
	c.noteFailedLogin()
	cause := contract.JournalCause(detail)
	c.holdForLogout(r, LoggedOutReason+" ("+cause+")", time.Now())
	c.TurnFailed(r.Key, false, LoggedOutReason+" ("+detail+")")
	c.lmu.Lock()
	r.nextTry = time.Now().Add(failurePauseMin)
	c.lmu.Unlock()
	c.journal("conversation %s: wake-up blocked on login (%s); messages requeued until connection returns",
		r.Key, cause)
}

func (c *Claude) startFirstLoginWatch(key, job string, since time.Time) {
	c.watchMu.Lock()
	if c.watchStop == nil {
		c.watchStop = make(chan struct{})
	}
	stop := c.watchStop
	select {
	case <-stop:
		c.watchMu.Unlock()
		return
	default:
	}
	c.watchWg.Add(1)
	c.watchMu.Unlock()
	go func() {
		defer c.watchWg.Done()
		c.watchFirstLogin(key, job, since, stop)
	}()
}

func (c *Claude) stopWatches() {
	c.watchMu.Lock()
	if c.watchStop == nil {
		c.watchStop = make(chan struct{})
	}
	stop := c.watchStop
	select {
	case <-stop:
	default:
		close(stop)
	}
	c.watchMu.Unlock()
	c.watchWg.Wait()
}

func (c *Claude) watchFirstLogin(key, job string, since time.Time, stop <-chan struct{}) {
	detail := c.jobBlockedOnLoginUntil(job, since, stop)
	if detail == "" {
		return
	}
	c.noteFailedLogin()
	c.TurnFailed(key, true, LoggedOutReason+" ("+detail+")")
}
