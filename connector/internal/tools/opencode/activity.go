package opencode

// Tokens: the step_finish usage of each turn, summed. Context: the total of the
// last step, a real fill level: each step sends the whole conversation (measured:
// a resumed turn reads the previous one from the cache).

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

type tokens struct {
	Input          int64  `json:"input"`
	Output         int64  `json:"output"`
	CacheRead      int64  `json:"cache_read"`
	CacheWrite     int64  `json:"cache_write"`
	Requests       int64  `json:"requests"`
	Turns          int64  `json:"turns"`
	WithCacheWrite bool   `json:"with_cache_write,omitempty"`
	Context        int64  `json:"context,omitempty"`
	ContextAt      string `json:"context_at,omitempty"`
}

func (a *Agent) noteResult(c *conversation, r Result, output string) {
	if r.Session != "" {
		a.attach(c, r.Session, "turn output")
	}
	if c == nil {
		return
	}
	a.Mu.Lock()
	key := turnspine.TurnKey(c.SpinePersisted()) // a live turn names itself; a readopted one was named by the base
	steered, errs := turnspine.Hands{}, ""
	if ev := c.SpinePersisted(); ev != nil {
		steered, errs = turnspine.HandsOf(ev), ev.Errors
	}
	if key == "" {
		key, steered, errs = c.settling, c.settlingSteered, c.settlingErrs
	}
	c.settling, c.settlingSteered, c.settlingErrs = "", turnspine.Hands{}, ""
	conv := c.SpineKey()
	a.Mu.Unlock()
	a.finishSteers(conv, key, steered, output)
	removeServerFiles(errs) // a helper killed with its turn leaves them
	a.settleCount(c, key, output)
	a.Mu.Lock()
	if m := c.Model; m != "" && c.Tokens != nil {
		c.TurnModel = m
	}
	a.Mu.Unlock()
	a.persist()
}

// Each reading first reconciles a re-adopted turn whose end may have been lost.
func (a *Agent) ReadTurnState(s *contract.LocalSession) (bool, bool, error) {
	a.Mu.Lock()
	c := a.Convs[s.Key]
	a.Mu.Unlock()
	if c == nil {
		return false, false, nil
	}
	a.reconcileTurn(c)
	a.Mu.Lock()
	defer a.Mu.Unlock()
	return a.turnBusy(c), true, nil
}

func (a *Agent) ReadTurnStateCondition(s *contract.LocalSession) string {
	return a.followedCondition(s)
}

// No permission wait: `--auto` answers them.
func (a *Agent) ReadActivity(s *contract.LocalSession) (contract.Activity, bool, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	c := a.Convs[s.Key]
	if c == nil {
		return contract.Activity{}, false, nil
	}
	if a.turnBusy(c) {
		return contract.Activity{State: contract.ActivityWorking, Detail: "tour", Since: c.SpineTurnSince()}, true, nil
	}
	return contract.Activity{State: contract.ActivityIdle, Since: c.TurnEnd}, true, nil
}

func (a *Agent) ReadActivityCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

func (a *Agent) ReadTokens(s *contract.LocalSession) (*contract.Tokens, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	c := a.Convs[s.Key]
	if c == nil || c.Tokens == nil {
		return nil, nil
	}
	t := c.Tokens
	return &contract.Tokens{Input: t.Input, Output: t.Output, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite,
		Requests: t.Requests, WithCacheWrite: t.WithCacheWrite, WithRequests: t.Requests > 0}, nil
}

func (a *Agent) ReadTokensCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

// 0 when unknown: the gauge then takes the window Odea declares.
func (a *Agent) ReadContext(s *contract.LocalSession) (*contract.Context, error) {
	a.Mu.Lock()
	c := a.Convs[s.Key]
	if c == nil || c.Tokens == nil || c.Tokens.Context <= 0 {
		a.Mu.Unlock()
		return nil, nil
	}
	used, at, model := c.Tokens.Context, c.Tokens.ContextAt, c.Model
	a.Mu.Unlock()
	return &contract.Context{Used: used, Max: int64(a.windowOf(model)), At: at, Nature: contract.NatureFill}, nil
}

func (a *Agent) ReadContextCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

func (a *Agent) ReadModel(s *contract.LocalSession) (string, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	c := a.Convs[s.Key]
	if c == nil {
		return "", nil
	}
	if m := c.TurnModel; m != "" {
		return m, nil
	}
	return c.Model, nil
}

func (a *Agent) ReadModelCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

func (a *Agent) followedCondition(s *contract.LocalSession) string {
	if s == nil {
		return "unreadable session"
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if a.Convs[s.Key] == nil {
		return "conversation not spawned by this connector"
	}
	return ""
}
