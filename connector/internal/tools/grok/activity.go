package grok

// Turn state, activity, token totals, and context fill level of a Grok Build
// conversation. Tokens sum all per-response `usage` events across turns;
// context tracks the last `usage` event's total (real fill level).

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

// noteResult: the session of a finished turn, then its steps not yet counted
// (stepcount.go counts the others while the turn runs), persisted. The turn is
// named by its persisted record, or by the key the settling hook kept for a
// readopted turn.
func (a *Agent) noteResult(c *conversation, r Result, output string) {
	if r.Session != "" {
		a.attach(c, r.Session, "turn output")
	} else if r.HasEvents && c.SessionUUID != "" {
		a.attach(c, c.SessionUUID, "identifier set at spawn")
	}
	a.Mu.Lock()
	key := turnspine.TurnKey(c.SpinePersisted())
	if key == "" {
		key = c.settling
	}
	c.settling = ""
	a.Mu.Unlock()
	a.settleCount(c, key, output)
	a.Mu.Lock()
	if r.Steps > 0 {
		if r.Model != "" {
			c.TurnModel = r.Model
		} else if c.Model != "" {
			c.TurnModel = c.Model
		}
	}
	a.Mu.Unlock()
	a.Persist()
}

// ReadTurnState: contract.ReadsTurnState.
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

// ReadActivity: contract.ReadsActivity.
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

// ReadTokens: contract.ReadsTokens.
func (a *Agent) ReadTokens(s *contract.LocalSession) (*contract.Tokens, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	c := a.Convs[s.Key]
	if c == nil || c.Tokens == nil {
		return nil, nil
	}
	t := c.Tokens
	return &contract.Tokens{
		Input:          t.Input,
		Output:         t.Output,
		CacheRead:      t.CacheRead,
		CacheWrite:     t.CacheWrite,
		Requests:       t.Requests,
		WithCacheWrite: t.WithCacheWrite,
		WithRequests:   t.Requests > 0,
	}, nil
}

func (a *Agent) ReadTokensCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

// ReadContext: contract.ReadsContext — fill level of the last `usage` event.
func (a *Agent) ReadContext(s *contract.LocalSession) (*contract.Context, error) {
	a.Mu.Lock()
	c := a.Convs[s.Key]
	if c == nil || c.Tokens == nil || c.Tokens.Context <= 0 {
		a.Mu.Unlock()
		return nil, nil
	}
	used, at, model := c.Tokens.Context, c.Tokens.ContextAt, c.TurnModel
	if model == "" {
		model = c.Model
	}
	a.Mu.Unlock()
	// windowOf may wait on `grok models` (up to 30 s): never under the adapter
	// lock, the whole adapter would freeze meanwhile.
	window := a.windowOfFn
	if window == nil {
		window = a.windowOf
	}
	return &contract.Context{Used: used, Max: int64(window(model)), At: at, Nature: contract.NatureFill}, nil
}

func (a *Agent) ReadContextCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

// ReadModel: contract.ReadsModel.
func (a *Agent) ReadModel(s *contract.LocalSession) (string, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	c := a.Convs[s.Key]
	if c == nil {
		return "", nil
	}
	if c.TurnModel != "" {
		return c.TurnModel, nil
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
