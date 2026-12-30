package connector

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const (
	intakeClosure    = 90 * time.Second
	interruptedCause = "the connector stopped before finishing this action, which may have started: check `odea pulse` before requesting it again"
)

type ledgerEntry struct {
	Type   string        `json:"type"`
	Result *ActionResult `json:"result,omitempty"`
}

type actionLedger struct {
	mu          sync.Mutex
	path        string
	open        map[string]ledgerEntry
	interrupted map[string]ledgerEntry
	polling     bool
	closedUntil time.Time
}

func (c *Connector) SetActionsFile(path string) {
	c.actions.mu.Lock()
	defer c.actions.mu.Unlock()
	c.actions.path = path
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &c.actions.interrupted)
	}
	if err != nil && !os.IsNotExist(err) {
		c.Journal(fmt.Sprintf("unfinished actions unreadable (%v)", err))
	}
}

func (c *Connector) saveActions() {
	if c.actions.path == "" {
		return
	}
	all := maps.Clone(c.actions.interrupted)
	if all == nil {
		all = map[string]ledgerEntry{}
	}
	maps.Copy(all, c.actions.open)
	raw, err := json.Marshal(all)
	if err == nil {
		err = machine.WriteAtomic(c.actions.path, raw, 0o600)
	}
	if err != nil {
		c.Journal(fmt.Sprintf("unfinished actions not kept (%v)", err))
	}
}

func (c *Connector) CloseIntake() {
	c.actions.mu.Lock()
	defer c.actions.mu.Unlock()
	c.actions.closedUntil = c.toolClock.orReal().now().Add(intakeClosure)
}

func (c *Connector) OpenIntake() {
	c.actions.mu.Lock()
	defer c.actions.mu.Unlock()
	c.actions.closedUntil = time.Time{}
}

func (c *Connector) intakeClosed() bool {
	return c.toolClock.orReal().now().Before(c.actions.closedUntil)
}

func (c *Connector) beginPoll() bool {
	c.actions.mu.Lock()
	defer c.actions.mu.Unlock()
	if c.intakeClosed() {
		return false
	}
	c.actions.polling = true
	return true
}

func (c *Connector) endPoll(taken []decodedAction) {
	c.actions.mu.Lock()
	defer c.actions.mu.Unlock()
	c.actions.polling = false
	if len(taken) == 0 {
		return
	}
	if c.actions.open == nil {
		c.actions.open = map[string]ledgerEntry{}
	}
	for _, a := range taken {
		c.actions.open[a.idStr] = ledgerEntry{Type: a.typ}
	}
	c.saveActions()
}

func (c *Connector) settleAction(id string, res *ActionResult) {
	c.actions.mu.Lock()
	defer c.actions.mu.Unlock()
	entry, ok := c.actions.open[id]
	if !ok {
		return
	}
	entry.Result = res
	c.actions.open[id] = entry
	c.saveActions()
}

func (c *Connector) finishAction(id string) {
	c.actions.mu.Lock()
	defer c.actions.mu.Unlock()
	if _, ok := c.actions.open[id]; !ok {
		return
	}
	delete(c.actions.open, id)
	c.saveActions()
}

func (c *Connector) ActionsInFlight() []string {
	c.actions.mu.Lock()
	defer c.actions.mu.Unlock()
	var out []string
	for _, id := range slices.Sorted(maps.Keys(c.actions.open)) {
		out = append(out, "action "+id+" "+c.actions.open[id].Type)
	}
	if c.actions.polling && c.intakeClosed() {
		out = append(out, "action poll")
	}
	return out
}

func (c *Connector) reportInterrupted(report func(id string, res *ActionResult)) {
	c.actions.mu.Lock()
	left := maps.Clone(c.actions.interrupted)
	c.actions.mu.Unlock()
	for _, id := range slices.Sorted(maps.Keys(left)) {
		res := left[id].Result
		if res == nil {
			res = interruptedResult(left[id].Type)
		}
		c.Journal(fmt.Sprintf("action %s: left unfinished by the previous process, reporting %s", id, res.Status))
		report(id, res)
		c.actions.mu.Lock()
		delete(c.actions.interrupted, id)
		c.saveActions()
		c.actions.mu.Unlock()
	}
}

func interruptedResult(actionType string) *ActionResult {
	if actionType == CapToolUpdate {
		return toolUpdateResult(apiv3.ToolUpdateResult{Cause: apiv3.ToolUpdateFailed})
	}
	return result("failed", interruptedCause)
}
