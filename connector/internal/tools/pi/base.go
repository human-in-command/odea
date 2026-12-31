package pi

// The pi hooks of the shared base (tools/turnspine) — what differs per tool:
// a new conversation, the facts read from Pi's output, resumable or not,
// preparing a turn. The core reads them from its own fields.

import (
	"os"
	"strconv"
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

// SpineFirstPending: the session file carries no model yet.
func (c *conversation) SpineFirstPending() bool { return c == nil || c.TurnModel == "" }

// newConv: a fresh pi conversation for a spawn job (the job is also the Pi
// `--session-id`).
func (a *Agent) newConv(job, root string, l contract.Launch, model, thinking string) *conversation {
	c := &conversation{
		Record:   turnspine.NewRecord(job, job, root, strings.TrimSpace(l.Repository), l.Role, model),
		Thinking: thinking,
	}
	provider := strings.TrimSpace(l.Provider)
	if provider == "" && l.Access().HoldsAPIKey() && model != "" {
		provider = turnspine.ModelPrefix(model)
	}
	c.SetSpineProvider(provider)
	c.SetSpineAccountKey(strings.TrimSpace(l.AccountKey))
	c.SetSpineAccountType(strings.TrimSpace(l.AccountType))
	c.SetSpineAccess(l.Access())
	if l.BriefMsg > 0 {
		// The launch prompt carries the brief in full: marked delivered before
		// DeclareLaunch opens delivery, so the stream can never hand it to the
		// turn a second time (a steer would repeat it).
		c.SetSpineAcks([]string{strconv.FormatInt(l.BriefMsg, 10)})
	}
	return c
}

// collectFacts: parses the turn's event stream, then reads the session file
// for the durable totals / context / model (never estimated), and reports
// what was read — the verdict is the base's Classify.
func (a *Agent) collectFacts(c *conversation, output, errs string) turnspine.Facts {
	r := ParseEvents(output)
	if r.Session == "" {
		r.Session = c.Key
	}
	if info := a.readSessionFile(c.Key); info.ID != "" {
		if r.Model == "" {
			r.Model = info.Model
			r.Provider = info.Provider
		}
		if r.Thinking == "" {
			r.Thinking = info.Thinking
		}
		a.noteSession(c, info)
	}
	if r.Provider == "" && c.SpineProvider() != "" {
		r.Provider = c.SpineProvider()
	}
	return turnspine.Facts{
		Tool: Tool, Session: r.Session, Settled: r.Settled, Aborted: r.Aborted,
		Outcome: r.outcome, ErrMessage: r.ErrMessage, ErrStatus: r.ErrStatus,
		Stderr: errs, Requests: r.Requests, Text: r.Text, LastTool: r.LastTool,
		Provider: r.Provider, RateLimited: r.RateLimited(),
		PlanExhausted: r.RateLimited() && c.SpineAccess().HoldsAPIKey(),
	}
}

// resumable: the session id is ours — once Pi wrote the session file, the
// next message resumes it (a 429 first turn included: the brief is in the
// session file).
func (a *Agent) resumable(c *conversation) bool {
	return sessionFileFor(a.sessionsDir, c.Key) != ""
}

// prepareTurn: the pi pre-flight of a batch turn — the shared checks, then
// one `pi --mode json --session-id <job>` process per batch, in the repo, with
// the session identity in its environment.
func (a *Agent) prepareTurn(key string, batch []turnspine.Entry) (turnspine.TurnPrep[*conversation], int, bool) {
	empty := turnspine.TurnPrep[*conversation]{}
	c, folder, bin, name, ok, outcome := turnspine.PreTurnChecked(&a.Core, key)
	if !ok {
		return empty, outcome, false
	}
	a.Mu.Lock()
	id := *c
	a.Mu.Unlock()
	parts := []string{batchHeader(name)}
	for _, e := range batch {
		parts = append(parts, e.Text)
	}
	argv, promptFile, err := a.turnArgvAndPrompt(a.Goos, bin, Turn{
		Invite:     strings.Join(parts, "\n\n"),
		Folder:     folder,
		SessionID:  id.Key,
		SessionDir: a.sessionsDir,
		Args:       turnspine.ConfArgs(&a.Core),
		Model:      id.Model,
		Thinking:   id.Thinking,
		PaidKey:    !id.SpineAccess().FreeOnly(),
	}, id.Key)
	if err != nil {
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	lease, err := turnspine.WakeCredential(&a.Core, c)
	var env []string
	if err == nil {
		env, err = a.accessEnv(turnspine.ConfEnv(&a.Core), id.Role, id.SpineAccess(), lease, turnspine.Identity(&a.Core, &id)...)
	}
	if err != nil {
		if promptFile != "" {
			_ = os.Remove(promptFile)
		}
		return empty, turnspine.TurnCredentialRefused(&a.Core, key, err), false
	}
	if err := a.checkGlobalMCP(env); err != nil {
		if promptFile != "" {
			_ = os.Remove(promptFile)
		}
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	return turnspine.TurnPrep[*conversation]{Conv: c, Folder: folder, Argv: argv, Env: env, PromptFile: promptFile}, 0, true
}

// renderFirstTurn: folds the first turn in — the shared base, under the pi name.
func (a *Agent) renderFirstTurn(c *conversation, output string, errTurn error, errs string, startedAt time.Time) {
	turnspine.RenderFirstTurn(&a.Core, c, output, errTurn, errs, startedAt)
}
