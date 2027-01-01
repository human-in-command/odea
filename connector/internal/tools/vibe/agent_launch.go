package vibe

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

func (a *Agent) chosenRepo(folder string) (mainTree, work string, err error) {
	a.mu.Lock()
	checked := a.checked
	a.mu.Unlock()
	p, err := machine.ResolveProject(folder, machine.ProjectRules{Home: a.home, Goos: a.goos,
		GitRoot: a.gitRoot, WorkRoot: a.workRoot, Real: machine.RealPath, Approved: checked})
	if err != nil {
		return "", "", err
	}
	return p.Root, p.Work, nil
}

func (a *Agent) confEnv() map[string]string {
	out := map[string]string{}
	maps.Copy(out, a.conf.OrEmpty().Env)
	return out
}

func (a *Agent) confArgs() []string {
	return slices.Clone(a.conf.OrEmpty().Args)
}

func (a *Agent) confMaxPrice() string {
	return strings.TrimSpace(a.conf.OrEmpty().MaxPrice)
}

func (a *Agent) turnEnv(extra map[string]string, role string, sup [][2]string) []string {
	return machine.LaunchEnv(os.Environ(), discardedEnv, extra, role, sup...)
}

func (*Agent) PermissionEffect(permission string) apiv3.PermissionEffect {
	return contract.UnpromptedOnly(permission)
}

func (a *Agent) Launch(l contract.Launch) (*contract.LaunchedSession, error) {
	bin := a.binary(l.Binary)
	if bin == "" {
		return nil, contract.NewRefusal("vibe not found on this machine")
	}
	mainTree, root, err := a.chosenRepo(l.Folder)
	if err != nil {
		return nil, err
	}
	if err := a.approved(mainTree); err != nil {
		return nil, err
	}
	// A global server outside the allowlist refuses before anything is declared.
	env := l.Env
	if len(env) == 0 {
		env = a.confEnv()
	}
	if err := a.checkGlobalMCP(a.turnEnv(env, l.Role, nil)); err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	lease, err := a.launchCredential(l, root, a.turnEnv(env, l.Role, nil))
	if err != nil {
		return nil, turnspine.CredentialLaunchError(err)
	}
	model := strings.TrimSpace(l.Model)
	if model == "" {
		model = a.defaultModel()
	}
	thinking := strings.TrimSpace(strings.ToLower(l.Reasoning))
	_, caps := a.cliVersionAndCaps(bin)

	a.mu.Lock()
	declare := a.declare
	a.number++
	job := fmt.Sprintf("vibe-%d-%d", time.Now().Unix(), a.number)
	a.mu.Unlock()
	if declare == nil {
		return nil, contract.NewRefusal("connector cannot declare this session (no hook fires in vibe --prompt)")
	}
	resend := resendBrief(l.Thread, l.BriefMsg)
	instruction, _ := firstPrompt("", nil, l.Instruction, resend, a.goos)
	args := append(a.confArgs(), l.Args...)
	turn := Turn{
		Invite:               instruction,
		Folder:               root,
		Args:                 args,
		Model:                model,
		Thinking:             thinking,
		MaxPrice:             a.confMaxPrice(),
		SupportsModelFlag:    caps.ModelFlag,
		SupportsOutputDir:    caps.OutputDir,
		SupportsThinkingFlag: caps.ThinkingFlag,
	}
	if _, err := VibeCommand(a.goos, bin, turn); err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	c, d, err := a.declareLaunch(declare, job, root, l, model, thinking)
	if err != nil {
		return nil, contract.NewFailure("session not declared to Odea, vibe not started: %v", err)
	}
	prompt, note := firstPrompt(d.Welcome, func() string { return a.shortSheet(c.SID) }, l.Instruction, resend, a.goos)
	if note != "" {
		a.journal("launch %s: %s (session %d)", job, note, c.SID)
	}
	unit := turnUnitName(c)
	outputDir := ""
	if caps.OutputDir {
		outputDir = a.exportDirFor(unit)
	}
	turn.Invite = prompt
	turn.OutputDir = outputDir
	argv, _ := VibeCommand(a.goos, bin, turn)
	sup := append(a.identity(c), [2]string{"ODEA_VIBE_JOB", job})
	if model != "" {
		sup = append(sup, [2]string{"VIBE_ACTIVE_MODEL", model})
	}
	a.keepCredential(c, lease)
	startedAt := time.Now()
	input, err := turnspine.WritePrompt(a.turnsRoot(), unit, cleanPrompt(prompt))
	var t currentTurn
	var scope string
	if err == nil {
		t, scope, err = a.launchProcess(argv, root, a.accessEnv(a.turnEnv(env, l.Role, sup), lease), unit, input)
	}
	if err != nil {
		turnspine.PromptFile{Path: input}.Remove()
		a.mu.Lock()
		c.Terminated, c.awaitsFirst = true, false
		a.mu.Unlock()
		a.persist()
		if outputDir != "" {
			_ = os.RemoveAll(outputDir)
		}
		return nil, contract.NewFailure("vibe failed to start: %v", err)
	}
	a.memorize(c, t, scope, true, nil, outputDir, input, startedAt)
	a.journal("spawn %s: turn started in %s (session %d, model %s)", job, root, c.SID, model)
	a.inBackground(func() { a.followFirstTurn(c, t, outputDir, startedAt) })
	return &contract.LaunchedSession{Job: job, Name: l.Name, Via: "vibe --prompt", SessionKey: job}, nil
}

func (a *Agent) declareLaunch(declare func(contract.Signal) (contract.Declared, error), job, root string,
	l contract.Launch, model, thinking string) (*conversation, contract.Declared, error) {
	c := &conversation{
		Key: job, Job: job, Folder: root, Repository: strings.TrimSpace(l.Repository), Role: l.Role,
		Model: model, Thinking: thinking, awaitsFirst: true, Managed: managedKeyOf(l.Access()),
	}
	a.retain(c)
	d, err := declare(contract.Signal{
		Tool: Tool, Key: job, Cwd: root, Repository: c.Repository, Role: c.Role,
		Source: "startup", Action: l.Action,
	})
	if err != nil {
		a.mu.Lock()
		delete(a.convs, job)
		delete(a.byJob, job)
		a.mu.Unlock()
		a.persist()
		return nil, d, err
	}
	a.mu.Lock()
	c.SID, c.Code = d.SessionID, d.Code
	a.mu.Unlock()
	a.persist()
	a.journal("spawn %s declared (session %d); %s", job, d.SessionID, d.Wakeup)
	return c, d, nil
}

func (a *Agent) identity(c *conversation) [][2]string {
	out := [][2]string{{"ODEA_SESSION_ID", fmt.Sprint(c.SID)}}
	if c.Code != "" {
		out = append(out, [2]string{"ODEA_SESSION_CODE", c.Code})
	}
	a.mu.Lock()
	readProof := a.sessionProof
	a.mu.Unlock()
	if readProof != nil {
		if proof := readProof(Tool, c.Key, c.SID); proof != "" {
			out = append(out, [2]string{"ODEA_SESSION_PROOF", proof})
		}
	}
	return out
}

// Vibe 3.x writes `--output-dir/export.json` and `session/meta.json`; Vibe 2.22.x, or a missing export, falls back to `$VIBE_HOME/logs/session/`.
func (a *Agent) collectResult(c *conversation, output, errs string, exitErr error, outputDir string, startedAt time.Time) (Result, string) {
	streamRes := ParseOutput(output)
	var exportRes, metaRes Result
	if outputDir != "" {
		if raw, err := os.ReadFile(filepath.Join(outputDir, "export.json")); err == nil {
			exportRes = ParseExportJSON(raw)
		}
		if raw, err := os.ReadFile(filepath.Join(outputDir, "session", "meta.json")); err == nil {
			metaRes = ParseSessionMeta(raw)
		}
	}
	if exportRes.Session == "" && metaRes.Session == "" {
		if vh := a.vibeHome(); vh != "" {
			sessionsDir := filepath.Join(vh, "logs", "session")
			metaRes = FindSessionInDir(sessionsDir, c.Folder, startedAt, streamRes.MessageIDs, a.claimedSessions(c.Key))
		}
	}
	return a.maskResult(c, MergeResults(streamRes, exportRes, metaRes, errs, exitErr), errs)
}

func (a *Agent) claimedSessions(exceptKey string) map[string]bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := map[string]bool{}
	for k, c := range a.convs {
		if k != exceptKey && c != nil && c.Conversation != "" {
			out[c.Conversation] = true
		}
	}
	return out
}

func (a *Agent) followFirstTurn(c *conversation, t currentTurn, outputDir string, startedAt time.Time) {
	output, errTurn := t.Result()
	errs := t.Errors()
	a.mu.Lock()
	if c.turn == t {
		c.turn = nil
	}
	finished := c.Terminated
	a.mu.Unlock()
	defer func() {
		a.eraseTurn(c, t)
		a.mu.Lock()
		c.awaitsFirst = false
		a.mu.Unlock()
		if q, ok := a.deliveries.ByKey(c.Key).(*turnspine.Queue[*conversation]); ok {
			q.Restart()
		}
	}()
	if finished {
		a.keys.Forget(c.Key)
		a.journal("spawn %s: ended during its first turn (%s)", c.Job, exitCode(errTurn))
		return
	}
	a.renderFirstTurn(c, output, errTurn, errs, outputDir, startedAt)
}

func (a *Agent) renderFirstTurn(c *conversation, output string, errTurn error, errs string, outputDir string, startedAt time.Time) {
	code := exitCode(errTurn)
	if errors.Is(errTurn, errProcessExited) {
		code = "readopted"
	}
	r, errs := a.collectResult(c, output, errs, errTurn, outputDir, startedAt)
	a.noteResult(c, r)
	if err := r.Err(); err != nil {
		a.reportRateLimit(c, r)
		err = withErrors(fmt.Errorf("%w (%s)", err, code), errs)
		if !contract.ModelGone(err.Error()) && a.refusedKey(c, true, r.ErrStatus, err.Error()) {
			return
		}
		if a.conversationOf(c) != "" {
			a.journal("spawn %s: first turn failed, conversation resumable: %v", c.Job, contract.JournalCause(err.Error()))
			a.TurnFailed(c.Key, true, err.Error())
		} else {
			a.journal("spawn %s: first turn failed, no conversation to resume: %v", c.Job, contract.JournalCause(err.Error()))
			a.TurnGaveUp(c.Key, true, err.Error())
		}
		return
	}
	a.journal("launch %s: first turn completed (%s, conversation %s, %s)", c.Job, code, r.Session, a.saidReply(c, r.Text))
	a.reportKeyAccepted(c)
}

// `--resume` may write a new session snapshot carrying the full history: the next turn must resume the latest one.
func (a *Agent) attach(c *conversation, conv, source string) {
	a.mu.Lock()
	already := c.Conversation == conv
	previous := c.Conversation
	c.Conversation = conv
	a.mu.Unlock()
	if already {
		return
	}
	a.persist()
	if previous != "" {
		a.journal("conversation %s: Vibe session updated (%s, was %s)", c.Key, conv, previous)
		return
	}
	a.journal("spawn %s: Vibe session %s attached (%s)", c.Job, conv, source)
}

func (a *Agent) conversationOf(c *conversation) string {
	a.mu.Lock()
	conv := c.Conversation
	var outDir string
	if c.Persisted != nil {
		outDir = c.Persisted.OutputDir
	}
	a.mu.Unlock()
	if conv != "" {
		return conv
	}
	if outDir != "" {
		if raw, err := os.ReadFile(filepath.Join(outDir, "export.json")); err == nil {
			if r := ParseExportJSON(raw); r.Session != "" {
				a.attach(c, r.Session, "turn export")
				return r.Session
			}
		}
	}
	return ""
}
