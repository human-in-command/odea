package gemini

import (
	"strconv"
	"time"

	"odea/connector/internal/incidents"
)

// defaultACPTurnIdleTimeout: an in-flight `session/prompt` that shows no ACP
// progress, no transcript advance, for this long is a zombie turn: the busy
// state is cleared so delivery resumes instead of freezing forever.
const defaultACPTurnIdleTimeout = 30 * time.Minute

// isACPTurnStalled is pure: it reports whether the newest proof of life among
// the turn start, the last ACP notification, and the transcript modification
// (only when the transcript actually advanced past the turn) is older than
// timeout.
func isACPTurnStalled(now, turnSince, lastProgress, transcriptMod time.Time, transcriptAdvanced bool, timeout time.Duration) bool {
	if timeout <= 0 {
		return false
	}
	latest := newest(turnSince, lastProgress)
	if transcriptAdvanced {
		latest = newest(latest, transcriptMod)
	}
	if latest.IsZero() {
		return false
	}
	return now.Sub(latest) > timeout
}

func newest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// acpTurnTimeoutDetails is the JSON payload for Incident.Details on an ACP turn timeout.
type acpTurnTimeoutDetails struct {
	Reason         string `json:"reason"`
	StalledMinutes int    `json:"stalled_minutes"`
	PromptID       int64  `json:"prompt_id"`
	TimeoutMinutes int    `json:"timeout_minutes"`
}

// acpTurnSnapshot: the state of an in-flight ACP turn read under Agent.mu.
type acpTurnSnapshot struct {
	inTurn       bool
	conv         string
	code         string
	sessionID    int64
	promptID     int64
	stepBefore   int
	turnSince    string
	lastProgress time.Time
}

// acpTurnSnapshotOf reads the turn state of c under the agent lock, including
// the engine's last ACP progress and usage_update timestamps.
func (a *Agent) acpTurnSnapshotOf(c *conversation) acpTurnSnapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := acpTurnSnapshot{
		inTurn:     c.inACPTurn && !c.Terminated && !c.awaitsFirst,
		conv:       c.Conversation,
		code:       c.Code,
		sessionID:  c.SID,
		promptID:   c.promptIDACP,
		stepBefore: c.acpStepBefore,
		turnSince:  c.TurnSince,
	}
	if s.inTurn && c.acp != nil {
		s.lastProgress = c.acp.LastProgress()
		if used, at := c.acp.LastContext(); used > 0 {
			if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
				s.lastProgress = newest(s.lastProgress, t)
			}
		}
	}
	return s
}

// expireStalledACPTurnWith clears a zombie ACP turn of conversation c: a turn
// whose session/prompt never returned, whose transcript stopped advancing, and
// which has no live run_command child under enginePID. The stuck engine is
// closed and persisted so settle(ch) unblocks and requeues unentered messages.
func (a *Agent) expireStalledACPTurnWith(c *conversation, ts transcriptState) bool {
	if c == nil {
		return false
	}
	s := a.acpTurnSnapshotOf(c)
	if !s.inTurn || s.conv == "" {
		return false
	}
	var turnSince time.Time
	if t, err := time.Parse(time.RFC3339Nano, s.turnSince); err == nil {
		turnSince = t
	}
	transcriptAdvanced := ts.known && ts.lastStep > s.stepBefore
	timeout := a.acpTurnIdleTimeout
	if timeout <= 0 {
		timeout = defaultACPTurnIdleTimeout
	}
	if !isACPTurnStalled(a.now(), turnSince, s.lastProgress, ts.modTime, transcriptAdvanced, timeout) {
		return false
	}
	enginePID := a.enginePIDOf(c)
	if a.hasBackgroundChild != nil || (a.goos == "linux" && enginePID > 0) {
		if a.checkBackgroundChild(enginePID, s.conv, true) {
			return false
		}
	}

	now := a.now()
	a.mu.Lock()
	// A new prompt may have replaced the stalled one while the transcript was
	// read unlocked: only expire the turn we measured.
	if !c.inACPTurn || c.Terminated || c.awaitsFirst || c.promptIDACP != s.promptID {
		a.mu.Unlock()
		return false
	}
	m := c.acp
	rel := c.ACPRelay
	c.acp = nil
	c.evictedACP = nil
	c.inACPTurn = false
	c.promptIDACP = 0
	c.acpStepBefore = -1
	c.acpMessages = nil
	c.TurnEnd = now.UTC().Format(time.RFC3339Nano)
	c.ACPRelay = nil
	alreadyReported := c.stalledPromptID == s.promptID
	c.stalledPromptID = s.promptID
	a.mu.Unlock()

	a.persist()
	if m != nil {
		cancelACPSession(m, s.conv)
		m.Close()
	} else if rel != nil {
		a.cutACPRelay(rel)
	}
	if alreadyReported {
		return true
	}
	stalledSince := newest(turnSince, s.lastProgress)
	if transcriptAdvanced {
		stalledSince = newest(stalledSince, ts.modTime)
	}
	mins := int(now.Sub(stalledSince) / time.Minute)
	incidents.Report(incidents.Incident{
		Kind:        incidents.KindSessionStuck,
		Severity:    incidents.SeverityError,
		SessionID:   s.sessionID,
		SessionCode: s.code,
		Tool:        "gemini",
		Message:     "gemini ACP turn stalled with no progress for " + strconv.Itoa(mins) + "m",
		Details: incidents.MarshalDetails(acpTurnTimeoutDetails{
			Reason:         "acp_turn_timeout",
			StalledMinutes: mins,
			PromptID:       s.promptID,
			TimeoutMinutes: int(timeout / time.Minute),
		}),
		OccurredAt: now.UTC().Format(time.RFC3339Nano),
	})
	return true
}
