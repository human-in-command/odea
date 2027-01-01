// The connector's actions (extracted from loops.go, which mixed actions,
// background loops and detection): `Run` handles an action read by long
// poll (`GET /api/v3/connector/actions`) — spawn, terminate, browse a folder.
package connector

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/incidents"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

// maxReportS: the bound of the replay of reportAction — beyond it, the
// server sweeper takes back the expired action; no point looping on it
// indefinitely on this machine (found in acceptance testing: a permanent 4xx
// — for example the action already expired by the sweeper — would otherwise
// block the action loop forever on this single report). A variable, not a
// constant: a demonstration can reduce it without waiting 10 minutes.
var maxReportS = 10 * time.Minute

// ActionResult is the typed result payload posted to
// POST /api/v3/connector/actions/{action_id}/result.
type ActionResult struct {
	Status     string `json:"status"`
	Detail     any    `json:"detail"`
	ReasonCode string `json:"reason_code,omitempty"`
	Data       any    `json:"data,omitempty"`
	ended      *endedSession
}

type terminateResultData struct {
	Job any `json:"job"`
}

// AllowedFolder follows `dossier_permis`. A linked git worktree of a
// repository that is itself allowed is allowed too, even under a hidden
// folder (Claude Code keeps its own under `.claude/worktrees/`).
func (c *Connector) AllowedFolder(folder string) (string, bool) {
	if folder == "" {
		return "", false
	}
	if real, ok := c.allowedFolder(folder); ok {
		return real, true
	}
	if !filepath.IsAbs(folder) { // `C:\…` too
		return "", false
	}
	return c.allowedWorktree(machine.RealPath(folder))
}

// allowedFolder: under an allowed root outside exclusions, or a declared
// repository (discovery, configuration).
func (c *Connector) allowedFolder(d string) (string, bool) {
	if r := c.Rules(); r != nil {
		if real, ok := machine.AllowedPath(d, r); ok {
			return real, true
		}
	}
	if filepath.IsAbs(d) {
		real := machine.RealPath(d)
		c.mu.Lock()
		defer c.mu.Unlock()
		for _, dep := range c.repos {
			for _, ch := range dep.paths {
				if ch == real {
					return real, true
				}
			}
		}
	}
	return "", false
}

// allowedWorktree: `reel` is a linked worktree (`.git` file, registered by
// its main repository), its main repository is allowed, and it is itself
// under a root of the machine or under that repository. Not a free pass for
// hidden folders: a hidden folder that is not a worktree stays excluded, and
// the browser (Browse) shows none of them.
//
// A subfolder of such a worktree is allowed too (a session was working in
// `…/.claude/worktrees/x/scripts`, and its successor is spawned there), if
// no component under the worktree root is excluded — what holds for a
// subfolder of an allowed repository.
func (c *Connector) allowedWorktree(real string) (string, bool) {
	if !machine.IsDir(real) {
		return "", false
	}
	root := real
	mainTree := machine.WorktreeOf(root)
	if mainTree == "" {
		// Not the root of a worktree: a subfolder of the closest working
		// tree? (a nested repository has its own: it is nobody's worktree,
		// WorktreeOf refuses it below.)
		tr := machine.WorkRoot(real)
		if tr == "" {
			return "", false
		}
		tr = machine.RealPath(tr)
		if _, inside := machine.UnderRoot(real, []string{tr}); !inside || tr == real {
			return "", false
		}
		if machine.ExcludedUnder(tr, real, c.Rules()) {
			return "", false
		}
		root = tr
		if mainTree = machine.WorktreeOf(root); mainTree == "" {
			return "", false
		}
	}
	mainTree, ok := c.allowedFolder(mainTree)
	if !ok {
		return "", false
	}
	if _, inside := machine.UnderRoot(root, []string{mainTree}); inside {
		return real, true
	}
	if r := c.Rules(); r != nil {
		if _, ok := machine.UnderRoot(root, r.Roots); ok {
			return real, true
		}
	}
	return "", false
}

func result(status string, detail any) *ActionResult {
	return &ActionResult{Status: status, Detail: detail}
}

func reasonOf(e contract.State) string {
	if n, ok := e.(contract.No); ok {
		return n.Reason
	}
	return "non"
}

func (c *Connector) repoPath(name, repo string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if repo == "" {
		return ""
	}
	return c.repos[name].paths[repo]
}

// declaredRepoPaths: the paths of the tool's declared repositories, so
// that the browser judges a folder by the repository that contains it.
func (c *Connector) declaredRepoPaths(name string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	lines := c.repos[name].detail
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if l.Path != "" {
			out = append(out, l.Path)
		}
	}
	return out
}

func errorStatus(err error) (*ActionResult, bool) {
	var r *contract.Refusal
	var e *contract.Failure
	switch {
	case errors.As(err, &r):
		return refusalResult(r), true
	case errors.As(err, &e):
		return result("failed", e.Reason), true
	}
	return nil, false
}

// notApproved: the spawn was refused because its project is not approved
// (contract.ProjectNotApprovedRefusal, whatever the tool).
func notApproved(err error) bool {
	return errors.Is(err, contract.ProjectNotApprovedRefusal)
}

// rereadAfterNotApproved: a spawn refused for "project not approved" may only
// race with an approval the connector has not read yet (the periodic read is
// every ConfigS). The configuration is reread at once; true when it changed,
// in which case the caller retries the spawn once. Unchanged, or unreadable:
// the refusal stands, without a retry.
func (c *Connector) rereadAfterNotApproved(id string) bool {
	change, err := c.ReadConfig()
	if err != nil {
		c.Journal(fmt.Sprintf("action %s: project not approved; configuration reread failed (%v)", id, err))
		return false
	}
	if !change {
		return false
	}
	c.mu.Lock()
	c.discoveredAt = time.Time{} // the new choices are discovered and declared again (as in Loop)
	c.mu.Unlock()
	select {
	case c.wakeup <- struct{}{}:
	default:
	}
	c.Journal(fmt.Sprintf("action %s: project not approved; configuration changed on reread, retrying the spawn once", id))
	return true
}

type decodedAction struct {
	idStr  string
	idNum  int64
	hasID  bool
	typ    string
	params json.RawMessage
}

func (d decodedAction) fields() (idStr string, idNum int64, hasID bool, typ string, params json.RawMessage) {
	return d.idStr, d.idNum, d.hasID, d.typ, d.params
}

// Run follows `executer`: an Odea action → its result.
func (c *Connector) Run(a apiv3.Action) (*ActionResult, error) {
	return c.runDecodedAction(decodedAction{
		idStr:  strconv.FormatInt(a.ID, 10),
		idNum:  a.ID,
		hasID:  a.ID > 0,
		typ:    a.Type,
		params: a.Parameters,
	})
}

func (c *Connector) runDecodedAction(d decodedAction) (*ActionResult, error) {
	idStr, idNum, hasID, typ, raw := d.fields()
	if typ == apiv3.ActionAccountCredentialProbe {
		return c.runCredentialProbe(idNum, raw), nil
	}
	if typ == apiv3.ActionAccountCredentialEntrust {
		return c.runKeyEntrust(idNum, raw), nil
	}
	// Every action names its tool; the rest is read once the type is known.
	_, values := apiv3.DecodeActionParameters[apiv3.ConsentParameters](raw)
	name, _ := rawString(values["tool"])
	o := c.tool(name)
	if o == nil || !contract.Contains(c.ServedTools(), name) {
		if c.ToolState(name) == "excluded" {
			return rejectedByOwner(name), nil
		}
		return result("rejected", "tool "+rawStr(values["tool"])+" not served by this machine"), nil
	}
	if typ == CapBrowse {
		p, _ := apiv3.DecodeActionParameters[apiv3.BrowseParameters](raw)
		return c.runBrowseAction(o, name, p)
	}
	// Not a capability: the owner's answer to what the installation declares,
	// taken whether or not the tool is confirmed for launches yet.
	if typ == apiv3.ActionLaunchConsentGive {
		return c.runConsentAction(idStr, name, o)
	}
	e, known := c.InstallationCapabilities(name)[typ]
	if !known {
		return result("unsupported", "unknown action "+typ+" for this connector"), nil
	}
	if n, ok := e.(contract.No); ok {
		return result("rejected", n.Reason), nil
	}
	oc := c.toolConf(name)
	switch typ {
	case CapToolUpdate:
		return c.runToolUpdate(idStr, name, o), nil
	case CapLaunch:
		p, values := apiv3.DecodeActionParameters[apiv3.SpawnParameters](raw)
		return c.runLaunchAction(idStr, idNum, hasID, name, e, oc, o, p, values)
	case CapEffort:
		p, _ := apiv3.DecodeActionParameters[apiv3.EffortParameters](raw)
		return runEffortAction(name, o, p)
	default:
		p, values := apiv3.DecodeActionParameters[apiv3.TerminateParameters](raw)
		return c.runTerminateAction(idStr, name, e, oc, o, p, values)
	}
}

func (c *Connector) runBrowseAction(o contract.Tool, name string, p apiv3.BrowseParameters) (*ActionResult, error) {
	r := c.Rules()
	e := contract.CapabilitiesOf(c.Machine, contract.LevelMachine, contract.ScopeMachine, r)[CapBrowse]
	if _, ok := e.(contract.Yes); !ok {
		return result("unsupported", reasonOf(e)), nil
	}
	if p.Reread && c.Reread(true) {
		if err := c.Declare(); err != nil {
			return nil, err
		}
		r = c.Rules()
	}
	var judge func(string) bool
	if j, ok := o.(contract.ApprovalJudge); ok {
		judge = j.ApprovalJudge()
	}
	// a folder takes the value of the declared repository that contains
	// it (the deepest), like the server's `depot_a_approuver`. The
	// tool's judge only knows the path it is given.
	if judge != nil {
		declared := c.declaredRepoPaths(name)
		base := judge
		judge = func(path string) bool {
			return machine.BrowserApproved(path, declared, base)
		}
	}
	var path string
	if p.Path != nil {
		path = *p.Path
	}
	tree, err := c.Machine.(contract.Browses).Browse(path, r, judge)
	if err != nil {
		if res, ok := errorStatus(err); ok && res.Status == "rejected" {
			return res, nil
		}
		return nil, err
	}
	res := result("done", nil)
	res.Data = treeView(tree)
	return res, nil
}

func launchOptionsFromConf(oc *config.ToolConfig) (env map[string]string, args []string, rc bool, bin string, errRes *ActionResult) {
	if oc.ArgsRejected() {
		return nil, nil, false, "", result("rejected", "args: expected a list of strings")
	}
	env = map[string]string{}
	maps.Copy(env, oc.Env)
	// Remote Control is a choice of the machine (`remote_control` true
	// in its configuration), no longer a default: it notifies the user's
	// phone, and the wake-up does not need it.
	rc = oc.RemoteControl != nil && *oc.RemoteControl
	return env, slices.Clone(oc.Args), rc, oc.Binary, nil
}

func launchPayer(accountType string) apiv3.AllowancePayer {
	if isAPIAccountType(accountType) {
		return apiv3.AllowancePayerPaid
	}
	return apiv3.AllowancePayerFree
}

func (c *Connector) validateLaunchModel(idStr, name string, spec contract.AccountCatalogSpec, model string, o contract.Tool) *ActionResult {
	if model == "" {
		return nil
	}
	if _, ok := o.(contract.ModelCatalog); !ok {
		return result("rejected", "model "+model+" not in "+name+" catalog on this machine")
	}
	if !catalogModelForAccount(o, spec, model) {
		// Odea knows it from another machine of the same subscription, or this
		// list is old: it is read again, then the tool has the last word.
		if r, ok := o.(contract.ModelsRefresher); ok {
			r.RefreshModels()
		}
		if !catalogModelForAccount(o, spec, model) {
			c.Journal(fmt.Sprintf("action %s: model %s not in the %s list read on this machine, the tool decides",
				idStr, model, name))
		}
	}
	return nil
}

func (c *Connector) runLaunchAction(idStr string, idNum int64, hasID bool, name string, e contract.State, oc *config.ToolConfig, o contract.Tool, p apiv3.SpawnParameters, values map[string]json.RawMessage) (*ActionResult, error) {
	path, fallback, refusal, err := c.launchFolder(name, e, p)
	if refusal != nil || err != nil {
		return refusal, err
	}
	if path == "" {
		return result("rejected", "repository "+rawStr(values["repository"])+" not allowed on this machine"), nil
	}
	env, args, rc, bin, errRes := launchOptionsFromConf(oc)
	if errRes != nil {
		return errRes, nil
	}
	// the requested model (absent or null: the tool's default — do not
	// read it as an omission), checked again against the catalogue of
	// the moment: Odea validated it at the request, the catalogue may
	// have changed since (like the roots: at both ends).
	provider := strings.TrimSpace(p.Provider)
	accountKey := strings.TrimSpace(p.AccountKey)
	accountType := strings.TrimSpace(p.AccountType)
	model := strings.TrimSpace(textOf(p.Model))
	if errRes := c.validateLaunchModel(idStr, name, contract.AccountCatalogSpec{
		ToolAccountID: p.ToolAccountID, Provider: provider, AccountKey: accountKey,
		AccountType: accountType, Payer: cmp.Or(p.Payer, launchPayer(accountType)),
		AccessMode: p.AccessMode, CredentialCustody: p.CredentialCustody,
	}, model, o); errRes != nil {
		return errRes, nil
	}
	// no more spawn mode; that of an old server is ignored (the session
	// starts as a full agent), and said in the log.
	if m := ignoredMode(values["mode"]); m != "" {
		c.Journal(fmt.Sprintf("action %s: mode %s ignored (launch modes have been removed: "+
			"session starts as full agent)", idStr, m))
	}
	requested := contract.Launch{
		Folder: path, Name: textOf(p.Name), Instruction: launchInstruction(textOf(p.Instruction), fallback), Role: textOf(p.Role),
		Repository: strings.TrimSpace(textOf(p.Repository)),
		Permission: c.LaunchPermission(name), RemoteControl: rc,
		Env: env, Args: args, Binary: bin, Model: model,
		Reasoning:      requestedReasoning(p.Reasoning),
		Isolation:      requestedIsolation(p.Isolation),
		PromptCacheTTL: requestedPromptCacheTTL(p.PromptCacheTTL),
		Thread:         positiveInt(p.ThreadID),
		BriefMsg:       positiveInt(p.BriefMessageID),
		Provider:       provider,
		AccountKey:     accountKey,
		AccountType:    accountType,
		ToolAccountID:  p.ToolAccountID,

		AccessMode: p.AccessMode, Payer: p.Payer, CredentialCustody: p.CredentialCustody,

		ColdStartMargin: c.coldStartMarginFor(accountKey, provider, accountType),
	}
	// the action number, which the session carries at its declaration.
	if hasID && idNum > 0 {
		requested.Action = idNum
	}
	if refusal := c.consentRefusal(name, path); refusal != nil {
		return refusal, nil
	}
	if requested.Isolation == "worktree" {
		if pr, perr := machine.ResolveProject(path, c.ProjectRules()); perr == nil && pr.Kind == machine.ProjectFolder {
			return result("rejected", "isolation worktree needs a project with versions: "+pr.Root+
				" is a plain folder, so the session would work in the folder itself; launch without --isolation"), nil
		}
	}
	launched, err := o.(contract.Launches).Launch(requested)
	if notApproved(err) && c.rereadAfterNotApproved(idStr) {
		launched, err = o.(contract.Launches).Launch(requested)
	}
	if err != nil {
		incidents.Report(incidents.Incident{
			Kind:     incidents.KindWakeFailure,
			Severity: incidents.SeverityError,
			Agent:    requested.Name,
			Tool:     name,
			Message:  fmt.Sprintf("spawn failed for %s: %v", name, err),
			Details: incidents.MarshalDetails(wakeFailureDetails{
				ActionID:   requested.Action,
				Repository: requested.Repository,
			}),
		})
		if res, ok := errorStatus(err); ok {
			return res, nil
		}
		return nil, err
	}
	detail := "job " + launched.Job
	detail += fallback.actionDetail()
	if launched.SessionKey == "" {
		detail += " (session key not read: session will not join automatically)"
	}
	if launched.Approval != "" {
		detail += " ; " + launched.Approval
	}
	res := result("done", detail)
	res.Data = launchedData(launched)
	return res, nil
}

type wakeFailureDetails struct {
	ActionID   int64  `json:"action_id"`
	Repository string `json:"repository"`
}

func runEffortAction(name string, o contract.Tool, p apiv3.EffortParameters) (*ActionResult, error) {
	// change on the fly the reasoning level of a living session — the
	// tool key designates the target, like the terminate outside spawn.
	// The capability being "oui" (checked above), the tool implements
	// the operation; its *Refusal/*Fail (conversation not held, turn in
	// flight, level refused by the engine) come up as refuse/echoue.
	key := p.SessionKey
	if key == "" {
		return result("rejected", "missing session_key: action does not specify target session"), nil
	}
	level := requestedReasoning(p.Reasoning)
	if level == "" {
		return result("rejected", "reasoning effort missing or malformed (one word: low, high, max…)"), nil
	}
	s, no := o.LocalSession(contract.SessionRef{SessionKey: key, AgentType: name})
	if no != nil {
		return result("rejected", no.Reason), nil
	}
	if err := o.(contract.SetsReasoning).SetReasoning(s, level); err != nil {
		if res, ok := errorStatus(err); ok {
			return res, nil
		}
		return nil, err
	}
	return result("done", "effort "+level+" set on "+key+" (effective on next turn)"), nil
}

func (c *Connector) runTerminateAction(idStr, name string, e contract.State, oc *config.ToolConfig, o contract.Tool, p apiv3.TerminateParameters, values map[string]json.RawMessage) (*ActionResult, error) {
	if p.Mode == ModeOutsideLaunch {
		yes, _ := e.(contract.Yes)
		return c.terminateOutsideLaunch(idStr, p, name, o, yes, rawStr(values["via"]))
	}
	detail, err := c.terminateAfterFlush(name, o.(contract.Terminates), p, oc)
	if err != nil {
		if res, ok := errorStatus(err); ok {
			return res, nil
		}
		return nil, err
	}
	if c.AfterTerminate != nil {
		if key := textOf(p.SessionKey); key != "" {
			c.AfterTerminate(name, key, "fin rendue par l'action "+idStr)
		}
	}
	res := result("done", detail)
	res.Data = terminateResultData{Job: rawAny(values["job"])}
	res.ended = terminated(name, textOf(p.SessionKey), p)
	return res, nil
}
