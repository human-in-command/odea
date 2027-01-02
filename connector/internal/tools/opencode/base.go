package opencode

import (
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

var (
	_ turnspine.Spine[*conversation]      = (*Agent)(nil)
	_ turnspine.Watcher[*conversation]    = (*Agent)(nil)
	_ turnspine.QueueHooks[*conversation] = (*Agent)(nil)
	_ turnspine.Conv                      = (*conversation)(nil)
	_ turnspine.BaseConv                  = (*conversation)(nil)
	_ contract.Delivery                   = (*turnspine.Queue[*conversation])(nil)
)

// No OpenCode session attached yet: a readopted first turn must await its result.
func (c *conversation) SpineFirstPending() bool { return c == nil || c.Conversation == "" }

func (a *Agent) newConv(job, root string, l contract.Launch, model, thinking string) *conversation {
	c := &conversation{
		Record:          turnspine.NewRecord(job, job, root, strings.TrimSpace(l.Repository), l.Role, model),
		Variant:         thinking,
		coldStartMargin: l.ColdStartMargin,
	}
	provider := strings.TrimSpace(l.Provider)
	if provider == "" && l.Access().HoldsAPIKey() && model != "" {
		provider = turnspine.ModelPrefix(model)
	}
	c.SetSpineProvider(provider)
	c.SetSpineAccountKey(strings.TrimSpace(l.AccountKey))
	c.SetSpineAccountType(strings.TrimSpace(l.AccountType))
	c.SetSpineAccess(l.Access())
	if major := strings.TrimSpace(l.ToolVersionMajor); isNumericMajor(major) {
		c.SetSpineToolVersionMajor(major)
	}
	c.SetSpineBinary(strings.TrimSpace(l.Binary))
	c.SetSpineAwaitsFirst(true)
	if l.BriefMsg > 0 {
		// Marked delivered before DeclareLaunch opens delivery: the stream must not
		// deliver the brief a second time.
		c.SetSpineAcks([]string{strconv.FormatInt(l.BriefMsg, 10)})
	}
	return c
}

func convMajor(c *conversation) string {
	if c == nil {
		return ""
	}
	return c.Major
}

func (a *Agent) collectFacts(c *conversation, output, errs string) turnspine.Facts {
	r := ParseOutputWith(driverByMajor(convMajor(c)), output)
	a.noteResult(c, r, output)
	errMessage := a.maskConvSecrets(c, r.ErrMessage)
	text := a.maskConvSecrets(c, r.Text)
	maskedErrs := a.maskConvSecrets(c, errs)
	wait := r.ShortWait()
	f := turnspine.Facts{
		Tool:        Tool,
		Session:     r.Session,
		Stderr:      maskedErrs,
		Requests:    int64(r.Steps),
		Text:        text,
		ErrMessage:  errMessage,
		ErrStatus:   r.ErrStatus,
		RateLimited: r.RateLimited(),
		ShortWait:   wait,
		Transient:   r.TransientUnavailable(),
		Provider:    a.turnProvider(c),
		RetryAfter:  r.AnnouncedDelay(),
		// the stop of the adapter states the plan; the words are not read again
		PlanExhausted: stoppedOnPlan(errMessage) ||
			(r.RateLimited() && c.SpineAccess().HoldsAPIKey() && !isBusyModel(strings.ToLower(errMessage)) && !wait),
	}
	if r.Err() != nil {
		f.Outcome = "error"
	} else {
		f.Settled = r.Steps > 0
	}
	// A turn stopped by the silence watcher re-pushes after the hour, not on
	// the default progression: the fact travels with the result.
	if s := strings.ToLower(r.ErrMessage); strings.HasPrefix(s, stoppedByConnector) && (contract.ModelGone(s) || planExhausted(s) && !wait) {
		f.RetryAfter = stoppedTurnRetry
	}
	return f
}

// The silent-watch stop is left out: nothing was refused there, the turn only
// stalled and keeps its report.
func stoppedOnPlan(message string) bool {
	s := strings.ToLower(strings.TrimSpace(message))
	return strings.HasPrefix(s, stoppedByConnector) && s != strings.ToLower(silentTurnMessage) &&
		!contract.ModelGone(s) && planExhausted(s) && !isShortWait(retryInText(s))
}

func (a *Agent) turnProvider(c *conversation) string {
	if c == nil {
		return FreeProvider
	}
	if p := strings.TrimSpace(c.SpineProvider()); p != "" {
		return p
	}
	if p, _, ok := strings.Cut(strings.TrimSpace(c.Model), "/"); ok && p != "" {
		return p
	}
	return FreeProvider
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
	a.Mu.Lock()
	id := *c
	a.Mu.Unlock()
	resumed := a.conversationOf(c)
	if resumed == "" {
		a.SpineJournal("conversation %s: cannot resume, no OpenCode session attached", key)
		a.TurnFailed(key, false, "cannot resume, no OpenCode session attached")
		return empty, turnspine.TurnFailed, false
	}
	parts := []string{turnspine.BatchHeader(name)}
	for _, e := range batch {
		parts = append(parts, e.Text)
	}
	invite := strings.Join(parts, "\n\n")
	major := strings.TrimSpace(id.SpineToolVersionMajor())
	if major == "" {
		major = strings.TrimSpace(id.Major)
	}
	if major == "" {
		major = a.majorOfBinary(bin)
	}
	drv := driverByMajor(major)
	if major == "" {
		drv = a.driverForBinary(bin)
	}
	argv, err := OpenCodeCommand(a.Goos, bin, Turn{Invite: invite, Folder: folder,
		Resumption: resumed, Args: a.confArgs(), Model: id.Model, Variant: id.Variant, Major: drv.Major(),
		PaidKey: !id.SpineAccess().FreeOnly()})
	if err != nil {
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	argv = a.withServer(argv, drv)
	lease, err := turnspine.WakeCredential(&a.Core, c)
	if err != nil {
		return empty, turnspine.TurnCredentialRefused(&a.Core, key, err), false
	}
	sup := turnspine.Identity(&a.Core, c)
	sup = append(sup, a.sideBySideDBSup(major, id.IsolatedDB, a.confEnv())...)
	env, err := a.accessEnv(folder, a.confEnv(), id.SpineRole(), id.SpineAccess(), lease, sup...)
	if err != nil {
		return empty, turnspine.TurnCredentialRefused(&a.Core, key, err), false
	}
	if err := a.checkGlobalMCP(env); err != nil {
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	prompt, err := turnspine.PipePrompt(a.SpineTurnsRoot(), turnspine.TurnUnitName(Tool, name), cleanPrompt(invite))
	if err != nil {
		return empty, turnspine.TurnRefused(&a.Core, key, err), false
	}
	return turnspine.TurnPrep[*conversation]{Conv: c, Folder: folder, Argv: argv, Env: env, PromptFile: prompt}, 0, true
}

// A transient 502/503 while the endpoint warms up is retried with the same
// command, within the cold-start margin.
func (a *Agent) firstRetry(c *conversation, output, _ string, attempt int, startedAt time.Time) time.Duration {
	if c == nil {
		return 0
	}
	r := ParseOutputWith(driverByMajor(convMajor(c)), output)
	if r.ShortWait() {
		return r.AnnouncedDelay()
	}
	if c.coldStartMargin <= 0 {
		return 0
	}
	if r.Err() == nil || !r.TransientUnavailable() {
		return 0
	}
	delay := r.RetryDelay(attempt + 1)
	remaining := startedAt.Add(c.coldStartMargin).Sub(a.clock())
	if remaining <= 0 {
		return 0
	}
	if delay > remaining {
		delay = remaining
	}
	return delay
}

func (a *Agent) watchTurnHook(c *conversation, ev *persistedTurn) {
	a.openCount(c, ev)
	go a.watchTurn(c, ev)
}

func (a *Agent) quotaReportHook(c *conversation, f turnspine.Facts) (string, string, time.Time, string, bool) {
	return quotaReport(c, f.RateLimited && !f.ShortWait, f.ErrMessage, time.Now())
}
