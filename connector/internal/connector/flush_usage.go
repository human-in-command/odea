package connector

// The final usage flush (#675): before the connector stops a session's
// process (an odea/session.terminate action — handoff, hibernation or plain
// terminate), it says the session's tokens one last time. Without it, the
// last turn is lost: the adapter totals it in memory, and the periodic
// activity round has not said it yet (ActivityToSend's cadence) when
// Terminate marks the conversation ended. Every call is bounded and every
// failure only logged: the stop itself must never wait on the flush.

import (
	"fmt"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// FlushUsageS bounds each call of the final flush (the sessions lookup and
// the activity send): the stop of the process is never delayed beyond that.
const FlushUsageS = 4 * time.Second

// flushTarget (pure): the session a terminate action names, as its key and
// its server id (nil when the action does not carry one). ok false: the
// action names no session (a terminate by job only), nothing to flush.
func flushTarget(p ActionParameters) (key string, sid *int64, ok bool) {
	key, _ = rawString(p.SessionKey)
	if key == "" {
		return "", nil, false
	}
	if n, found := rawInt64(p.SessionID); found {
		sid = &n
	}
	return key, sid, true
}

// sessionIDOfKey (pure): the server id of the session held by `key`, among
// the sessions Odea serves on this machine.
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

// FlushSessionUsage: the last best-effort usage reading of a session, sent
// through the activity route just before its process is stopped. It reuses
// the reading of the sessions round (readActivity) and the activity route,
// forcing the send: the cadence of the round no longer applies to a session
// about to disappear. A missing session, a tool that does not read tokens or
// a failed call is logged and forgotten — never an error for the caller.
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
	// the activity route keys on the server's session id; the terminate
	// action does not always carry it, so it is read back from the served
	// sessions (bounded like the rest of the flush).
	if sid == nil {
		raw, r, err := c.CallRaw("GET", "/api/v3/connector/sessions", nil, FlushUsageS, 0)
		if err != nil {
			c.Journal(fmt.Sprintf("final usage flush of %s %s: sessions unreadable: %v", name, key, err))
			return
		}
		n, found := sessionIDOfKey(servedSessions(raw, r), key)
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
		return // no tokens to say (capability absent or nothing counted)
	}
	k := sessionIDKey(a.SessionID)
	if e, ok := c.activities[k]; ok && sameSessionActivity(e.a, a) {
		return // identical reading already sent
	}
	body := activitySessionsBody{Sessions: []*SessionActivityView{a.View()}}
	if _, err := c.Call("PUT", "/api/v3/connector/activity", body, FlushUsageS, 0); err != nil {
		c.Journal(fmt.Sprintf("final usage flush of %s %s: unsent: %v", name, key, err))
		return
	}
	if c.activities == nil {
		c.activities = map[string]activitySend{}
	}
	c.activitySeq++
	c.activities[k] = activitySend{a: a, when: time.Now(), seq: c.activitySeq}
}

// servedSessions: the sessions of a GET /api/v3/connector/sessions answer
// (the same filter as ReadSessions).
func servedSessions(raw []byte, r any) []ServedSession {
	return decodeConnectorSessions(raw, r)
}

func terminateTarget(p ActionParameters, oc *config.ToolConfig) contract.TerminateTarget {
	job, _ := rawString(p.Job)
	key, _ := rawString(p.SessionKey)
	var binary string
	if oc != nil {
		binary = oc.Binary
	}
	return contract.TerminateTarget{
		Job:            job,
		Binary:         binary,
		SessionKey:     key,
		WithoutSession: rawTruthy(p.WithoutSession),
		StopLeftovers:  stopsLeftovers(p),
	}
}

// stopsLeftovers (pure): does this end leave nobody to use what the session
// left running? A handoff has its successor, and so does a hibernation, whose
// wake-up launches one. A reason absent or unknown stops nothing.
func stopsLeftovers(p ActionParameters) bool {
	reason, _ := rawString(p.EndReason)
	switch apiv3.SessionEndReason(reason) {
	case apiv3.SessionEndStopRequested, apiv3.SessionEndFailed:
		return true
	default:
		return false
	}
}

// terminateAfterFlush stops a spawned session's process once its final usage
// has been said (#675): after Terminate the conversation is ended and the
// periodic round will not say the last turn's tokens.
func (c *Connector) terminateAfterFlush(name string, t contract.Terminates, p ActionParameters, oc *config.ToolConfig) (string, error) {
	if key, sid, ok := flushTarget(p); ok {
		c.FlushSessionUsage(name, key, sid)
	}
	return t.Terminate(terminateTarget(p, oc))
}
