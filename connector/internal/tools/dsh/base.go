package dsh

import (
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

var (
	_ turnspine.Spine[*conversation]      = (*Agent)(nil)
	_ turnspine.QueueHooks[*conversation] = (*Agent)(nil)
	_ turnspine.Conv                      = (*conversation)(nil)
	_ turnspine.BaseConv                  = (*conversation)(nil)
	_ contract.Delivery                   = (*turnspine.Queue[*conversation])(nil)
)

func (c *conversation) SpineFirstPending() bool { return c == nil || c.SessionID == "" }

// The first turn runs without --session-id: dsh's own id is adopted from its first
// `session` event.
func (a *Agent) newConv(job, root string, l contract.Launch, model, _ string) *conversation {
	conv := &conversation{
		Record: turnspine.NewRecord(job, job, root, strings.TrimSpace(l.Repository), l.Role, model),
	}
	provider := strings.TrimSpace(l.Provider)
	if provider == "" && l.Access().HoldsAPIKey() {
		provider = turnspine.ModelPrefix(model)
	}
	conv.SetSpineProvider(provider)
	conv.SetSpineAccountKey(strings.TrimSpace(l.AccountKey))
	conv.SetSpineAccountType(strings.TrimSpace(l.AccountType))
	conv.SetSpineAccess(l.Access())
	return conv
}

func (a *Agent) collectFacts(c *conversation, output, errs string) turnspine.Facts {
	mask := a.secretMasker(c)
	output, errs = mask(output), mask(errs)
	r := ParseEvents(output)
	a.Mu.Lock()
	if r.Session != "" && c.SessionID == "" {
		c.SessionID = r.Session
	}
	if r.LastPhase != "" {
		c.LastPhase = r.LastPhase
	}
	id := c.SessionID
	if id == "" {
		id = r.Session
	}
	a.Mu.Unlock()
	var info Projection
	var ok bool
	if id != "" {
		info, ok = a.readProjection(id)
		if ok && info.Model != "" {
			r.Provider = strings.ToLower(strings.SplitN(info.Model, "/", 2)[0])
		}
	}
	a.noteSession(c, info, ok, r.Requests)
	return turnspine.Facts{
		Tool: Tool, Session: id, Settled: r.sawFinal, Outcome: r.outcome,
		ErrMessage: r.ErrMessage, ErrStatus: r.ErrStatus, Stderr: errs,
		Requests: r.Requests, Text: r.Text, LastTool: r.LastTool,
		Provider: r.Provider, RateLimited: r.RateLimited(),
		PlanExhausted: r.RateLimited() && c.SpineAccess().HoldsAPIKey(),
	}
}

func (a *Agent) resumable(c *conversation) bool {
	return c.SessionID != "" && a.sessionOnDisk(c, c.SessionID)
}

func (a *Agent) prepareTurn(key string, batch []turnspine.Entry) (turnspine.TurnPrep[*conversation], int, bool) {
	empty := turnspine.TurnPrep[*conversation]{}
	c, ok, outcome := turnspine.PreTurn(&a.Core, key)
	if !ok {
		return empty, outcome, false
	}
	a.Mu.Lock()
	if c.SessionID == "" {
		// The first turn gave up before its session event (nothing on disk): a fresh
		// session is never started without the brief, so the batch is abandoned.
		a.Mu.Unlock()
		a.SpineJournal("conversation %s: no dsh session id (the first turn gave up), batch abandoned", key)
		return empty, turnspine.TurnAbandon, false
	}
	a.Mu.Unlock()
	folder, bin, name, ok, outcome := turnspine.Checked(&a.Core, key, c)
	if !ok {
		return empty, outcome, false
	}
	a.Mu.Lock()
	account := a.AccountProvider
	id := *c
	a.Mu.Unlock()
	// The provider chosen at spawn, kept on the record so a restart remembers it.
	// On a local subscription the model's prefix is the endpoint's id, not a provider:
	// turnspine.OdeaProvider keeps "local" whatever the prefix.
	provider := id.SpineProvider()
	if provider == "" {
		provider = account
	}
	provider = turnspine.OdeaProvider(provider, id.Model)
	access := id.SpineAccess()
	access.Provider = provider
	lease, err := turnspine.WakeCredential(&a.Core, c)
	if err != nil {
		return empty, turnspine.TurnCredentialRefused(&a.Core, key, err), false
	}
	guardEnv, err := a.accessEnv(turnspine.ConfEnv(&a.Core), id.Role, access, lease, turnspine.Identity(&a.Core, &id)...)
	if err != nil {
		return empty, turnspine.TurnCredentialRefused(&a.Core, key, err), false
	}
	if err := a.checkGlobalMCP(); err != nil {
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	if err := a.nodeGuard(bin, guardEnv); err != nil {
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	patch, err := a.writePatch(id.Key, provider, id.Model, !access.FreeOnly())
	if err != nil {
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	parts := []string{turnspine.BatchHeader(name)}
	for _, e := range batch {
		parts = append(parts, e.Text)
	}
	invite := strings.Join(parts, "\n\n")
	argv, err := DshCommand(a.Goos, bin, Turn{
		Invite:    invite,
		Folder:    folder,
		SessionID: id.SessionID, // always set here: a delivered turn resumes the session
		Patch:     patch,
		Args:      turnspine.ConfArgs(&a.Core),
	})
	if err != nil {
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	prompt, err := turnspine.PipePrompt(a.SpineTurnsRoot(), turnspine.TurnUnitName(Tool, name), turnspine.CleanPrompt(invite))
	if err != nil {
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	return turnspine.TurnPrep[*conversation]{Conv: c, Folder: folder, Argv: argv, Env: guardEnv, PromptFile: prompt}, 0, true
}

func (a *Agent) renderFirstTurn(c *conversation, output string, errTurn error, errs string, startedAt time.Time) {
	turnspine.RenderFirstTurn(&a.Core, c, output, errTurn, errs, startedAt)
}
