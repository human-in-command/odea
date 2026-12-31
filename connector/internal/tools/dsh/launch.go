package dsh

// Spawn and termination of a dsh conversation — the dsh-only prelude (provider
// normalization, route environment, Node guard, credential check, patch,
// two-phase prompt); the rest runs in the shared base (tools/turnspine).
//
// The first turn runs without `--session-id`; the dsh session id is read from
// the first `session` event of the output (kill-tested: PID alive → the id
// appears in the tailed output; PID dead with the line → adopted, the session
// is durable, the next turn resumes it; PID dead without it → nothing on
// disk, the turn is given up, no orphan).

import (
	"fmt"
	"os"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

// nodeGuard: refuses the launch when the Node running dsh is too old — dsh
// then stops without a word (`dsh --version` prints nothing, exit 0).
func (a *Agent) nodeGuard(bin string, env []string) error {
	if a.versionOf(bin, env) != "" {
		return nil
	}
	node := ""
	if a.nodeVersion != nil {
		node = a.nodeVersion(env)
	}
	if nodeTooOld(node) || node == "" {
		return contract.NewRefusal("dsh printed no version: the Node running it is too old (%s) — dsh needs Node >= 22 "+
			"and stops silently on older; refusing the launch", orUnknown(node))
	}
	return contract.NewRefusal("dsh --version printed no version under this environment (node %s); refusing the launch", node)
}

func orUnknown(s string) string {
	if s == "" {
		return "node not found on PATH"
	}
	return s
}

// Launch: contract.Launches.
func (a *Agent) Launch(l contract.Launch) (*contract.LaunchedSession, error) {
	bin := a.binary(l.Binary)
	if bin == "" {
		return nil, contract.NewRefusal("dsh not found on this machine")
	}
	mainTree, root, err := turnspine.ChosenRepo(&a.Core, l.Folder)
	if err != nil {
		return nil, err
	}
	if err := turnspine.Approved(&a.Core, mainTree); err != nil {
		return nil, err
	}
	provider := strings.ToLower(strings.TrimSpace(l.Provider))
	model := strings.TrimSpace(l.Model)
	if model != "" && !strings.Contains(model, "/") && provider != "" {
		model = provider + "/" + model
	}
	if model != "" {
		if err := ModelAllowedFor(model, l.Access().FreeOnly()); err != nil {
			return nil, contract.NewRefusal("%v", err)
		}
	}
	if provider == "" && model != "" {
		provider, _, _ = strings.Cut(model, "/")
	}
	// A local subscription: the model's prefix is the endpoint's id, not a
	// provider name — the Odea provider stays "local" (the rule lives once in
	// turnspine).
	provider = turnspine.OdeaProvider(provider, model)
	if provider != "" && model == "" {
		return nil, contract.NewRefusal("a model is required for dsh on provider %s (provider/model)", provider)
	}
	a.Mu.Lock()
	declare := a.Declare
	a.Number++
	job := fmt.Sprintf("dsh-%d-%d", time.Now().Unix(), a.Number)
	a.Mu.Unlock()
	if declare == nil {
		return nil, contract.NewRefusal("connector cannot declare this session (no hook fires in dsh headless)")
	}
	env0 := l.Env
	if len(env0) == 0 {
		env0 = turnspine.ConfEnv(&a.Core)
	}
	// The guards judge on the environment the turn will really have (the
	// connector's, plus the machine configuration's `env`, plus the launch's).
	access := l.Access()
	access.Provider = provider
	lease, err := turnspine.LaunchCredential(&a.Core, l)
	if err != nil {
		return nil, turnspine.CredentialLaunchError(err)
	}
	env, err := a.accessEnv(env0, l.Role, access, lease)
	if err != nil {
		return nil, secretRefusal(err)
	}
	if err := a.checkGlobalMCP(); err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	if err := a.nodeGuard(bin, env); err != nil {
		return nil, err
	}
	// dsh uses its own credentials (the route's environment variable in the
	// turn environment): a provider without a key readable by dsh is refused
	// here, no key is ever copied from another tool's configuration.
	if provider != "" && !a.dshReadable(provider, env) {
		return nil, contract.NewRefusal("no credential readable by dsh for provider %s (the route's environment variable in the launch environment, or a custom route in the headless profile): spawn refused", provider)
	}
	patch, err := a.writePatch(job, provider, model, !access.FreeOnly())
	if err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	resend := turnspine.ResendBrief(l.Thread, l.BriefMsg)
	instruction, _ := turnspine.FirstPrompt("", nil, l.Instruction, resend, a.Goos)
	args := append(turnspine.ConfArgs(&a.Core), l.Args...)
	turn := Turn{Invite: instruction, Folder: root, Patch: patch, Args: args}
	if _, err := DshCommand(a.Goos, bin, turn); err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	c, d, err := turnspine.DeclareLaunch(&a.Core, job, root, l, model, "")
	if err != nil {
		return nil, contract.NewFailure("session not declared to Odea, dsh not started: %v", err)
	}
	prompt, note := turnspine.FirstPrompt(d.Welcome, func() string { return a.shortSheet(c.SID) }, l.Instruction, resend, a.Goos)
	if note != "" {
		a.SpineJournal("launch %s: %s (session %d)", job, note, c.SID)
	}
	turn.Invite = prompt
	argv, _ := DshCommand(a.Goos, bin, turn)
	turnspine.KeepCredential(&a.Core, c, lease)
	finalEnv, rerr := a.accessEnv(env0, l.Role, access, lease,
		append(turnspine.Identity(&a.Core, c), [2]string{"ODEA_DSH_JOB", job})...)
	if rerr != nil {
		a.abandon(c)
		return nil, secretRefusal(rerr)
	}
	if _, err := turnspine.LaunchTurn(&a.Core, c, argv, root, finalEnv, ""); err != nil {
		return nil, err
	}
	a.SpineJournal("spawn %s: turn started in %s (session %d, model %s)", job, root, c.SID, model)
	return &contract.LaunchedSession{Job: job, Name: l.Name, Via: "dsh headless --json", SessionKey: job}, nil
}

func (a *Agent) abandon(c *conversation) {
	a.Mu.Lock()
	c.SetSpineTerminated(true)
	a.Mu.Unlock()
	a.persist()
}

// sessionOnDisk: dsh wrote the session somewhere under DSH_HOME (the session
// log directory, or the plain-JSON projection) — the session resumes.
func (a *Agent) sessionOnDisk(c *conversation, id string) bool {
	if id == "" {
		return false
	}
	if SessionDurable(a.homeDir, c.Folder, id) {
		return true
	}
	if p := projectionFor(a.homeDir, id); p != "" {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// readProjection: parses the projection file of `id` in the connector's dsh
// home. ok=false when unreadable — a missing reading is declared missing and
// leaves the former values alone.
func (a *Agent) readProjection(id string) (Projection, bool) {
	path := projectionFor(a.homeDir, id)
	if path == "" {
		return Projection{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Projection{}, false
	}
	return ParseProjection(raw), true
}

// noteSession: records the projection's durable readings and turn requests on
// the conversation. An unreadable projection changes nothing for tokens/context;
// within a readable one, a reading the file does not carry (context 0, empty
// model) leaves the former value alone.
func (a *Agent) noteSession(c *conversation, info Projection, ok bool, requests int64) {
	if !ok && requests <= 0 {
		return
	}
	a.Mu.Lock()
	t := c.Tokens
	if t == nil {
		t = &tokens{}
	}
	if ok {
		if info.Model != "" {
			c.TurnModel = info.Model
		}
		t.Input, t.Output = info.Tokens.Input, info.Tokens.Output
		t.CacheRead, t.CacheWrite = info.Tokens.CacheRead, info.Tokens.CacheWrite
		t.WithCacheWrite = info.Tokens.WithCacheWrite
		if info.Context > 0 {
			t.Context, t.ContextAt = info.Context, nowISO()
			t.Window = info.Window
		}
	}
	if requests > 0 {
		t.Requests += requests
		t.WithRequests = true
	}
	c.Tokens = t
	a.Mu.Unlock()
	a.persist()
}

// Terminate: contract.Terminates — the shared base, under the dsh name.
func (a *Agent) Terminate(target contract.TerminateTarget) (string, error) {
	return turnspine.Terminate(&a.Core, target)
}
