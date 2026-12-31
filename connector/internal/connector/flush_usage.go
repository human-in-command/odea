package connector

// Final usage flush (#675), before the process of a terminated session stops: without it the last
// turn is lost (the adapter totals it in memory, and the periodic round has not sent it yet). Every
// call is bounded and a failure only logged: the stop must never wait on the flush.

import (
	"fmt"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// Bound of each call of the final flush: the process stop is never delayed beyond it.
const FlushUsageS = 4 * time.Second

func flushTarget(p apiv3.TerminateParameters) (key string, sid *int64, ok bool) {
	key = textOf(p.SessionKey)
	if key == "" {
		return "", nil, false
	}
	return key, p.SessionID, true
}

func sessionIDOfKey(sessions []ServedSession, key string) (int64, bool) {
	if key == "" {
		return 0, false
	}
	for _, s := range sessions {
		if derefString(s.SessionKey) != key {
			continue
		}
		if s.hasIntID {
			return s.SessionID, true
		}
	}
	return 0, false
}

// Best-effort last usage reading of a session, sent at once before its process stops: the round's
// cadence does not apply to a session about to disappear. A missing session or a failed call is
// logged and forgotten, never an error for the caller.
func (c *Connector) FlushSessionUsage(name, key string, sid *int64) {
	if key == "" {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			c.Journal(fmt.Sprintf("final usage flush of %s %s: panic %v", name, key, r))
		}
	}()
	o := c.tool(name)
	if o == nil || !contract.Contains(c.ServedTools(), name) {
		return
	}
	s, no := o.LocalSession(contract.SessionRef{SessionKey: key, AgentType: name})
	if no != nil || s == nil {
		return
	}
	// The activity route keys on the server's session id, which the terminate action does not always
	// carry: it is read back from the served sessions, within the same bound.
	if sid == nil {
		raw, err := c.CallRaw("GET", "/api/v3/connector/sessions", nil, FlushUsageS, 0)
		if err != nil {
			c.Journal(fmt.Sprintf("final usage flush of %s %s: sessions unreadable: %v", name, key, err))
			return
		}
		n, found := sessionIDOfKey(servedSessions(raw), key)
		if !found {
			c.Journal(fmt.Sprintf("final usage flush of %s %s: session not served by Odea", name, key))
			return
		}
		sid = &n
	}
	states := contract.CapabilitiesOf(o, contract.LevelTool, contract.ScopeSession, s)
	c.activityMu.Lock()
	defer c.activityMu.Unlock()
	a, err := readActivity(o, s, states, sid)
	if err != nil {
		c.Journal(fmt.Sprintf("final usage flush of %s %s: unreadable: %v", name, key, err))
		return
	}
	if a == nil || a.Tokens == nil {
		return
	}
	k := sessionIDKey(a.SessionID)
	if e, ok := c.activities[k]; ok && sameSessionActivity(e.a, a) {
		return
	}
	body := activitySessionsBody{Sessions: []*SessionActivityView{a.View()}}
	if _, err := c.CallRaw("PUT", "/api/v3/connector/activity", body, FlushUsageS, 0); err != nil {
		c.Journal(fmt.Sprintf("final usage flush of %s %s: unsent: %v", name, key, err))
		return
	}
	if c.activities == nil {
		c.activities = map[string]activitySend{}
	}
	c.activitySeq++
	c.activities[k] = activitySend{a: a, when: time.Now(), seq: c.activitySeq}
}

func servedSessions(raw []byte) []ServedSession {
	return decodeConnectorSessions(raw)
}

func terminateTarget(p apiv3.TerminateParameters, oc *config.ToolConfig) contract.TerminateTarget {
	var binary string
	if oc != nil {
		binary = oc.Binary
	}
	return contract.TerminateTarget{
		Job:            textOf(p.Job),
		Binary:         binary,
		SessionKey:     textOf(p.SessionKey),
		WithoutSession: p.WithoutSession,
		StopLeftovers:  stopsLeftovers(p),
	}
}

// A handoff or a hibernation leaves a successor to use what the session left running. A missing
// or unknown reason stops nothing.
func stopsLeftovers(p apiv3.TerminateParameters) bool {
	switch apiv3.SessionEndReason(p.EndReason) {
	case apiv3.SessionEndStopRequested, apiv3.SessionEndFailed:
		return true
	default:
		return false
	}
}

// terminateAfterFlush stops a spawned session's process once its final usage
// has been said (#675): after Terminate the conversation is ended and the
// periodic round will not say the last turn's tokens.
func (c *Connector) terminateAfterFlush(name string, t contract.Terminates, p apiv3.TerminateParameters, oc *config.ToolConfig) (string, error) {
	if key, sid, ok := flushTarget(p); ok {
		c.FlushSessionUsage(name, key, sid)
	}
	return t.Terminate(terminateTarget(p, oc))
}
