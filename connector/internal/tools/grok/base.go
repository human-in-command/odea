package grok

import (
	"os"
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

// SpineFirstPending: no Grok session attached yet — a readopted first turn
// must await its result.
func (c *conversation) SpineFirstPending() bool {
	return c == nil || c.Conversation == ""
}

// The UUID the connector fixes for `-s <uuid>` is generated here, once per spawn.
func (a *Agent) newConv(job, root string, l contract.Launch, model, thinking string) *conversation {
	gen := a.genUUID
	if gen == nil {
		gen = newSessionUUID
	}
	c := &conversation{
		Record:      turnspine.NewRecord(job, job, root, strings.TrimSpace(l.Repository), l.Role, model),
		SessionUUID: gen(),
	}
	c.SetSpineProvider(Provider)
	if access := l.Access(); access.OdeaManaged() {
		c.SetSpineAccountKey(strings.TrimSpace(l.AccountKey))
		c.SetSpineAccountType(strings.TrimSpace(l.AccountType))
		c.SetSpineAccess(access)
	}
	c.SetSpineAwaitsFirst(true)
	return c
}

// contract.ClassifyFailure decides model_gone -> TurnGaveUp.
func (a *Agent) collectFacts(c *conversation, output, errs string) turnspine.Facts {
	r := ParseOutput(output)
	a.noteResult(c, r, output)
	f := turnspine.Facts{
		Tool:        Tool,
		Session:     r.Session,
		Stderr:      errs,
		Requests:    int64(r.Steps),
		Text:        r.Text,
		ErrMessage:  r.ErrMessage,
		ErrStatus:   r.ErrStatus,
		RateLimited: r.RateLimited(),
		Provider:    Provider,
	}
	if r.Err() != nil {
		f.Outcome = "error"
		// Without a JSON error, the cause is the end of stderr (an unknown model or an exhausted
		// quota is written there only); CauseFromStderr stops the report appending it again. A JSON
		// error keeps its own cause, "(HTTP 429)" included.
		if f.ErrMessage == "" {
			if e := turnspine.EndErrors(errs); e != "" {
				f.ErrMessage = e
				f.CauseFromStderr = true
			}
		}
	} else {
		f.Settled = true
	}
	return f
}

func (a *Agent) resumable(c *conversation) bool {
	return a.conversationOf(c) != ""
}

func (a *Agent) prepareTurn(key string, batch []turnspine.Entry) (turnspine.TurnPrep[*conversation], int, bool) {
	empty := turnspine.TurnPrep[*conversation]{}
	c, folder, bin, name, ok, outcome := turnspine.PreTurnChecked(&a.Core, key)
	if !ok {
		return empty, outcome, false
	}
	resumed := a.conversationOf(c)
	if resumed == "" {
		a.SpineJournal("conversation %s: cannot resume, no Grok session attached", key)
		a.TurnFailed(key, false, "cannot resume, no Grok session attached")
		return empty, turnspine.TurnFailed, false
	}
	if err := a.CheckPrivacyConfig(); err != nil {
		a.SpineJournal("conversation %s: resume refused, %v", key, err)
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	a.Mu.Lock()
	id := *c
	a.Mu.Unlock()
	parts := []string{turnspine.BatchHeader(name)}
	for _, e := range batch {
		parts = append(parts, e.Text)
	}
	prompt := strings.Join(parts, "\n\n")
	// The prompt goes to a private 0600 file (--prompt-file): every local user can read a
	// command line. It is deleted with the turn's outputs.
	promptFile := ""
	if pf, err := a.writePromptFile(turnspine.TurnUnitName(Tool, name), prompt); err == nil {
		promptFile = pf
	}
	argv, err := GrokCommand(a.Goos, bin, Turn{
		Invite:     prompt,
		PromptFile: promptFile,
		Folder:     folder,
		Resumption: resumed,
		Args:       a.confArgs(),
		Model:      id.Model,
	})
	if err != nil {
		if promptFile != "" {
			_ = os.Remove(promptFile)
		}
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	lease, err := a.resumeCredential(c, id.SpineAccess(), id.SpineRole())
	if err != nil {
		if promptFile != "" {
			_ = os.Remove(promptFile)
		}
		return empty, turnspine.TurnCredentialRefused(&a.Core, key, err), false
	}
	env := a.accessEnv(a.confEnv(), id.SpineRole(), lease, turnspine.Identity(&a.Core, c)...)
	if err := a.checkGlobalMCP(env); err != nil {
		if promptFile != "" {
			_ = os.Remove(promptFile)
		}
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	return turnspine.TurnPrep[*conversation]{Conv: c, Folder: folder, Argv: argv, Env: env, PromptFile: promptFile}, 0, true
}

// The quota may be written in the JSON error or on stderr only: QuotaExhaustion reads both.
func (a *Agent) quotaReportHook(c *conversation, f turnspine.Facts) (string, string, time.Time, string, bool) {
	r := Result{ErrMessage: f.ErrMessage, ErrStatus: f.ErrStatus}
	window, detail, exhausted := QuotaExhaustion(r, f.Stderr)
	if !exhausted {
		return "", "", time.Time{}, "", false
	}
	detail = turnspine.Summary(detail, "429")
	if len(detail) > 120 {
		detail = detail[:120]
	}
	return Provider, window, time.Time{}, detail, true
}
