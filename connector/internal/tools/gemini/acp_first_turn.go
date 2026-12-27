package gemini

import (
	"encoding/json"

	"odea/connector/internal/contract"
)

// firstACPTurnFailed: reports a failed first ACP turn — gave up when the
// provider withdrew the model, quota exhaustion via noteOutOfCredit, else TurnFailed.
func (a *Agent) firstACPTurnFailed(c *conversation, cause error) {
	if a.modelGone(c.Key, true, cause.Error()) {
		return
	}
	if OutOfCreditSign(cause.Error()) {
		a.noteOutOfCredit(c, cause.Error())
		return
	}
	a.TurnFailed(c.Key, true, cause.Error())
}

// followFirstACPTurn: runs the first turn of a spawn in `agy acp`, keeps the
// engine alive for its background tasks / subagents and the following turns, then
// wakes delivery if messages were waiting.
func (a *Agent) followFirstACPTurn(c *conversation, bin, prompt string, args []string, extraEnv map[string]string, initialMCP []json.RawMessage) {
	promptID := nextPromptID()
	since := a.beginACPTurn(c, promptID, true, nil, -1)
	evicted := false
	defer func() {
		if evicted {
			a.finishEvictedACPTurn(c, promptID)
			a.mu.Lock()
			c.awaitsFirst = false
			a.mu.Unlock()
			return
		}
		a.finishACPTurn(c, promptID)
		a.mu.Lock()
		c.awaitsFirst = false
		stillActive := c.inACPTurn
		a.mu.Unlock()
		if !stillActive {
			if l, ok := a.deliveries.ByKey(c.Key).(*agentDelivery); ok {
				l.restart()
			}
		}
	}()

	m, sessionID, err := a.ensureACPEngine(c, bin, c.Folder, c.Role, args, extraEnv, initialMCP)
	if err != nil {
		a.mu.Lock()
		finished := c.Terminated
		a.mu.Unlock()
		if finished {
			a.journal("spawn %s: ended during acp startup", c.Job)
			return
		}
		a.journal("spawn %s: failed to start first acp turn: %v", c.Job, contract.JournalCause(err.Error()))
		a.firstACPTurnFailed(c, err)
		return
	}
	// As soon as `session/new` succeeds, `c.Conversation` is attached: lifting
	// `awaitsFirst` and reading `acpStepBefore` also allows immediate steering if the
	// first turn itself starts a background task then writes `Done.`.
	stepBefore := a.lastTranscriptStep(sessionID)
	a.mu.Lock()
	if c.promptIDACP == promptID {
		c.acpStepBefore = stepBefore
		c.turnStepBefore = stepBefore
		if c.ACPRelay != nil {
			sa := stepBefore
			c.ACPRelay.InFlightTurn = true
			c.ACPRelay.First = true
			c.ACPRelay.PromptID = promptID
			c.ACPRelay.StepBefore = &sa
		}
	}
	c.awaitsFirst = false
	a.mu.Unlock()
	a.persist()

	ch, err := m.Prompt(promptID, sessionID, prompt, nil)
	if err != nil {
		closeACPSession(m, sessionID)
		m.Close()
		a.forgetACPEngine(c, m)
		a.journal("spawn %s: failed to send first acp prompt (conversation %s): %v", c.Job, sessionID, contract.JournalCause(err.Error()))
		a.firstACPTurnFailed(c, err)
		return
	}
	resp := <-ch
	a.mu.Lock()
	finished := c.Terminated
	replaces := c.lastACPPromptID > promptID
	stalled := c.stalledPromptID == promptID
	a.mu.Unlock()
	if finished {
		a.journal("spawn %s: ended during first acp turn", c.Job)
		return
	}
	if resp.Err != nil {
		if !m.Alive() {
			evicted = a.isEvictedACPTurn(c, m, promptID)
			a.forgetACPEngineIfDead(c, m)
		}
		if replaces && !stalled {
			return
		}
		a.journal("spawn %s: first acp turn failed (conversation %s): %v", c.Job, sessionID, contract.JournalCause(resp.Err.Error()))
		if !evicted {
			a.firstACPTurnFailed(c, resp.Err)
		}
		return
	}
	a.TurnSucceeded(c.Key)
	a.noteACPTokens(c, resp.Usage)
	a.noteModel(c)
	a.journal("launch %s: first turn completed (acp, conversation %s, %s)", c.Job, sessionID, a.saidReplyFrom(since, resp.Text))
}
