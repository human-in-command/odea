package connector

import (
	"fmt"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const (
	toolRestLimit = 10 * time.Minute
	toolRestEvery = 5 * time.Second
)

type toolClock struct {
	now   func() time.Time
	sleep func(time.Duration)
}

func (k toolClock) orReal() toolClock {
	if k.now == nil || k.sleep == nil {
		return toolClock{now: time.Now, sleep: time.Sleep}
	}
	return k
}

func awaitRest(rest func() (func(), bool), clock toolClock, limit, every time.Duration) (func(), bool) {
	deadline := clock.now().Add(limit)
	for {
		if release, ok := rest(); ok {
			return release, true
		}
		left := deadline.Sub(clock.now())
		if left <= 0 {
			return nil, false
		}
		clock.sleep(min(every, left))
	}
}

func (c *Connector) runToolUpdate(id, name string, tool contract.Tool) *ActionResult {
	c.mu.Lock()
	inst := c.installations[name]
	c.mu.Unlock()
	updates, ok := tool.(contract.Updates)
	if !ok || inst == nil {
		return toolUpdateResult(apiv3.ToolUpdateResult{Cause: apiv3.ToolUpdateFailed})
	}
	release, ok := awaitRest(func() (func(), bool) { return c.restTool(name, tool, inst) },
		c.toolClock.orReal(), toolRestLimit, toolRestEvery)
	if !ok {
		return toolUpdateResult(apiv3.ToolUpdateResult{Cause: apiv3.ToolUpdateToolBusy, VersionBefore: inst.Version})
	}
	defer func() {
		release()
		if c.OnToolReleased != nil {
			c.OnToolReleased()
		}
	}()
	return toolUpdateResult(c.updateHeldTool(id, name, tool, updates))
}

func toolUpdateResult(outcome apiv3.ToolUpdateResult) *ActionResult {
	status := "done"
	if outcome.Cause != "" {
		status = "failed"
	}
	res := result(status, nil)
	res.Data = outcome
	return res
}

func (c *Connector) updateHeldTool(id, name string, tool contract.Tool, updates contract.Updates) apiv3.ToolUpdateResult {
	before, err := detectOn(tool)
	if err != nil || before == nil {
		c.Journal(fmt.Sprintf("action %s: %s not detected before its update (%v)", id, name, err))
		return apiv3.ToolUpdateResult{Cause: apiv3.ToolUpdateFailed}
	}
	outcome := apiv3.ToolUpdateResult{VersionBefore: before.Version}
	if _, err := updates.Update(before); err != nil {
		c.Journal(fmt.Sprintf("action %s: update of %s failed: %v", id, name, err))
		outcome.Cause = apiv3.ToolUpdateFailed
		return outcome
	}
	after, err := detectOn(tool)
	if err != nil || after == nil {
		c.Journal(fmt.Sprintf("action %s: %s not detected after its update (%v)", id, name, err))
		outcome.Cause = apiv3.ToolUpdateFailed
		return outcome
	}
	if after.Version == "" {
		c.Journal(fmt.Sprintf("action %s: %s has no readable version after its update", id, name))
		outcome.Cause = apiv3.ToolUpdateFailed
		return outcome
	}
	outcome.VersionAfter = after.Version
	if after.Version == before.Version {
		outcome.Cause = apiv3.ToolUpdateVersionUnchanged
		return outcome
	}
	c.declareUpdatedTool(id, name, tool, after)
	return outcome
}

func (c *Connector) declareUpdatedTool(id, name string, tool contract.Tool, inst *contract.Installation) {
	c.mu.Lock()
	c.installations[name] = inst
	c.mu.Unlock()
	if r, ok := tool.(contract.ModelsRefresher); ok {
		r.RefreshModels()
	}
	if err := c.Declare(); err != nil {
		c.Journal(fmt.Sprintf("action %s: %s updated, declaration failed (%v)", id, name, err))
	}
}

func (c *Connector) restTool(name string, tool contract.Tool, inst *contract.Installation) (func(), bool) {
	if c.toolBusy(name, tool, inst) {
		return nil, false
	}
	release, ok := c.holds.hold(name)
	if !ok {
		return nil, false
	}
	if c.toolBusy(name, tool, inst) {
		release()
		return nil, false
	}
	return release, true
}

func (c *Connector) toolBusy(name string, tool contract.Tool, inst *contract.Installation) (busy bool) {
	defer func() {
		if r := recover(); r != nil {
			c.Journal(fmt.Sprintf("%s: activity unreadable (%T)", name, r))
			busy = true
		}
	}()
	if t, ok := tool.(contract.TurnsInFlight); ok && len(t.TurnsInFlight()) > 0 {
		return true
	}
	served, err := c.ReadSessions()
	if err != nil {
		c.Journal(fmt.Sprintf("%s: sessions unreadable (%v)", name, err))
		return true
	}
	for _, s := range served {
		if s.AgentType != name {
			continue
		}
		if local, no := tool.LocalSession(refOf(s)); no == nil && c.sessionBusy(tool, local) {
			return true
		}
	}
	sessionSource, ok := tool.(contract.ListsSessions)
	if !ok || sessionSource.ListSessionsCondition(inst) != "" {
		return false
	}
	local, err := sessionSource.ListSessions()
	if err != nil {
		c.Journal(fmt.Sprintf("%s: local sessions unreadable (%v)", name, err))
		return true
	}
	for i := range local {
		if c.sessionBusy(tool, &local[i]) {
			return true
		}
	}
	return false
}

func (c *Connector) sessionBusy(tool contract.Tool, session *contract.LocalSession) bool {
	states := contract.CapabilitiesOf(tool, contract.LevelTool, contract.ScopeSession, session)
	if yes(states, CapTurn) {
		inTurn, known, err := tool.(contract.ReadsTurnState).ReadTurnState(session)
		if err != nil || (known && inTurn) {
			return true
		}
	}
	if !yes(states, CapActivity) {
		return false
	}
	a, known, err := tool.(contract.ReadsActivity).ReadActivity(session)
	if err != nil {
		return true
	}
	return known && (a.State == contract.ActivityWorking || a.State == contract.ActivityWaiting || a.Background)
}
