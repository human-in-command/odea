// The wake-up of a conversation spawned by Odea as a background session
// (`claude --bg --resume`), outside the connector's group. A `-p` turn is bounded
// and takes its background tasks with it when it ends; the background session
// lives until it is ended.
//
// Remote Control is not needed for this wake-up (measured on CLI 2.1.312: same
// job, same conversation, session alive after the turn) and sends notifications
// to the user's phone. The wake-up no longer asks for it; a conversation spawned
// with it loses it at its next wake-up.
//
// These stay on the -p turn (wake.go): the conversations linked by a hook shim
// (opened at the terminal or on the desktop — moving them to the background would
// change their home, and risk a copy if the user reopens them) and, after two
// failed background wake-ups in a row, the conversation that failed them:
// delivery never regresses.
package claude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"odea/connector/internal/contract"
)

const (
	bgWakeTimeout         = 60 * time.Second // the `claude --bg --resume` hands back control
	wakeTranscriptMissing = 15 * time.Minute // transcript purged: no loop
	bgWakeMaxFailures     = 2                // failures in a row before the -p fallback
)

// wakeProofTimeout: the wake-up text seen in the transcript (variable: tests
// shorten it).
var wakeProofTimeout = 30 * time.Second

// aliveInRegistry: does a live process of the registry (~/.claude/sessions, same
// procStart) carry this conversation?
func (c *Claude) aliveInRegistry(key string) bool {
	if key == "" || !c.hasPrimitive() {
		return false
	}
	for _, e := range c.Registry() {
		if rawStr(e.SessionID) == key {
			return true
		}
	}
	return false
}

// backgroundWake: does this conversation wake as a background session?
// Spawned by Odea (a `--bg` job, not a hook shim link), a known name, and not
// fallen back to -p.
func (c *Claude) backgroundWake(r *launchedConversation) bool {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	if r.printFallback || !jobRe.MatchString(r.Job) {
		return false
	}
	if r.Name == "" {
		c.completeFromJob(r)
	}
	return r.Name != ""
}

// completeFromJob: an entry from before this change re-reads its name, its
// Remote Control and its model from the state the CLI keeps of its job
// (`~/.claude/jobs/<job>/state.json`: `name`, `respawnFlags`) — lmu held.
func (c *Claude) completeFromJob(r *launchedConversation) {
	b, err := os.ReadFile(filepath.Join(c.root, "jobs", r.Job, "state.json"))
	if err != nil {
		return
	}
	var st struct {
		Name         string   `json:"name"`
		RespawnFlags []string `json:"respawnFlags"`
	}
	if json.Unmarshal(b, &st) != nil || st.Name == "" {
		return
	}
	r.Name = st.Name
	// A job from before the option has no `--settings`: it was spawned under the
	// regime of the time (worktree), which it keeps at wake-up.
	r.Isolation = "worktree"
	for i, f := range st.RespawnFlags {
		switch f {
		case "--settings":
			if i+1 < len(st.RespawnFlags) {
				var settings struct {
					PromptCacheTTL string `json:"promptCacheTtl"`
					Worktree       *struct {
						BgIsolation string `json:"bgIsolation"`
					} `json:"worktree"`
				}
				if json.Unmarshal([]byte(st.RespawnFlags[i+1]), &settings) == nil {
					if settings.Worktree != nil && settings.Worktree.BgIsolation == "none" {
						r.Isolation = "aucune"
					}
					r.PromptCacheTTL = normalizePromptCacheTTL(settings.PromptCacheTTL)
				}
			}
		case "--remote-control":
			r.RemoteControl = true
		case "--model":
			if i+1 < len(st.RespawnFlags) {
				r.Model = st.RespawnFlags[i+1]
			}
		case "--effort":
			if i+1 < len(st.RespawnFlags) {
				r.Reasoning = st.RespawnFlags[i+1]
			}
		}
	}
	c.persist()
}

// wakeInBackground: `claude --bg --resume` in a scope, waited for until
// it hands back control (piloter holds it in the watch of this delivery alone).
// Success: code 0, the conversation's job (not a copy), and the text seen in the
// transcript — its messages are then reported as delivered. Otherwise they go
// back to waiting, after the failure pause; on the second failure in a row, the
// conversation falls back to the -p turn.
func (c *Claude) wakeInBackground(l *claudeDelivery, r *launchedConversation, msgs []string) {
	transcript := c.transcriptPath(l.key)
	if transcript == "" {
		c.postponeForMissingTranscript(l.key, r)
		return
	}
	text, taken := ResumeText(msgs)
	if len(taken) == 0 {
		return
	}
	carried := c.inProgressFolder(l.key)
	if !takeInProgress(carried, taken) {
		return
	}
	job := c.wakeSettingsOf(r)
	// ended since the start of piloter? Neither `claude rm`, nor wake-up.
	if c.finishedBeforeWake(r, "before removing job") {
		return
	}
	if !c.clearStoppedJob(r, l.key, job) {
		return
	}
	before := int64(0)
	if st, err := os.Stat(transcript); err == nil {
		before = st.Size()
	}
	// re-checked JUST before starting — removing the job (`claude rm`, service
	// started if needed, two attempts at most) gives an end the time to arrive.
	if c.finishedBeforeWake(r, "before claude --bg --resume") {
		return
	}
	res := c.resumeInBackground(l.key, job, text)
	// an end that arrived DURING the start (Finish marks it before its
	// `claude stop`, which may have run before the CLI restarted the job): the woken
	// job is stopped here, its messages discarded.
	if c.isFinished(r) {
		c.stopFinishedWake(job.bin, job.id, res.fresh)
		c.finishedBeforeWake(r, "during claude --bg --resume")
		return
	}
	reason, said := c.wakeFailure(job, res, transcript, before, text)
	if reason != "" {
		c.settleFailedWake(r, job.id, res, reason, said)
		return
	}
	// (C): the text is in the transcript, but the task may have stopped at once on
	// the login (observed one night) — its messages then go back to the queue.
	if detail := c.jobBlockedOnLogin(job.id, res.start); detail != "" {
		c.wakeBlockedOnLogin(r, detail)
		return
	}
	c.settleWake(r, l.key, carried)
	c.journal("conversation %s woken in background: claude --bg --resume, job %s, %q, %d message(s)",
		l.key, job.id, job.name, len(taken))
}

// postponeForMissingTranscript: without transcript there is nothing to resume;
// the messages are kept and the wake-up retried later.
func (c *Claude) postponeForMissingTranscript(key string, r *launchedConversation) {
	c.lmu.Lock()
	r.nextTry = time.Now().Add(wakeTranscriptMissing)
	r.fail("conversation transcript not found (purged?)")
	c.lmu.Unlock()
	c.journal("conversation %s: transcript missing (purged?), wake-up impossible; messages kept, retrying in %s",
		key, wakeTranscriptMissing)
}

// takeInProgress: the carried messages move to the in-progress folder; false
// if it cannot be created (they stay pending).
func takeInProgress(folder string, taken []string) bool {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return false
	}
	for _, f := range taken {
		_ = move(f, filepath.Join(folder, filepath.Base(f)))
	}
	return true
}

// wakeSettings: what the wake-up needs of a conversation, copied out of the lock.
type wakeSettings struct {
	id, bin, folder, mode, name, model, effort, isolation, promptCacheTTL string
	env                                                                   map[string]string
}

func (c *Claude) wakeSettingsOf(r *launchedConversation) wakeSettings {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	return wakeSettings{
		id: r.Job, bin: r.Binary, folder: r.Folder, mode: r.Mode, name: r.Name, model: r.Model,
		effort: r.Reasoning, isolation: r.Isolation, promptCacheTTL: r.PromptCacheTTL, env: r.Env,
	}
}

// clearStoppedJob: the stopped job removed before the resume. False: the
// removal was refused, the conversation goes to the -p turn.
//
// The job at rest is still listed, `--bg --resume` would start as a copy; and a
// refused `rm` stays refused durably (measured on a Windows machine: three
// refusals in a row, at night then on retry). The wake-up goes straight to the -p
// turn, which resumes the conversation by its key without `rm`.
func (c *Claude) clearStoppedJob(r *launchedConversation, key string, job wakeSettings) bool {
	why, said := c.removeStoppedJob(job.bin, key, job.id)
	if why == "" {
		return true
	}
	c.failedWake(r, why, said)
	c.lmu.Lock()
	r.printFallback, r.nextTry = true, time.Time{}
	c.lmu.Unlock()
	c.journal("conversation %s: background wake-up impossible (job %s not removed), falling back to -p turn", key, job.id)
	return false
}

// bgResume: what `claude --bg --resume` handed back.
type bgResume struct {
	start  time.Time
	code   int
	output string
	fresh  string // the job the CLI says it started ("": none)
	err    error
}

func (c *Claude) resumeInBackground(key string, job wakeSettings, text string) bgResume {
	start := time.Now()
	unit := fmt.Sprintf("odea-claude-%s-%d-%d", job.id, time.Now().UnixMilli(), resumeNumber.Add(1))
	cmd := c.outsideService(BgResumeCommand(job.bin, key, job.mode, job.name, job.model, job.effort, job.isolation, job.promptCacheTTL, text), unit)
	code, out, errs, err := c.runCLI(cmd, job.folder, BgLaunchEnv(os.Environ(), job.env), bgWakeTimeout)
	output := strings.TrimSpace(out + errs)
	return bgResume{start: start, code: code, output: output, fresh: ReadBgJob(output), err: err}
}

// wakeFailure: what failed ("": the wake-up succeeded) and the CLI's own
// words. A copy is stopped and removed here.
func (c *Claude) wakeFailure(job wakeSettings, res bgResume, transcript string, before int64, text string) (reason, said string) {
	if reason, said = resumeFailure(res); reason != "" {
		return reason, said
	}
	if res.fresh != job.id {
		c.removeCopy(job.bin, res.fresh)
		return fmt.Sprintf("CLI spawned a copy (job %s, not %s): copy stopped and removed", res.fresh, job.id), ""
	}
	marker := resumeMarker(text)
	if marker != "" && waitMarker(transcript, before, marker, wakeProofTimeout) != nil {
		return fmt.Sprintf("wake-up left no trace in transcript after %s", wakeProofTimeout), ""
	}
	return "", ""
}

// resumeFailure: the command itself failed, or started no job. Pure.
func resumeFailure(res bgResume) (reason, said string) {
	switch {
	case res.err != nil:
		return "claude --bg --resume : " + ErrorName(res.err), ""
	case res.code != 0 || res.fresh == "":
		return fmt.Sprintf("claude --bg --resume (code %d)", res.code), contract.Prefix(res.output, 300)
	}
	return "", ""
}

// resumeMarker: what proves in the transcript that the text arrived, taken
// after the resume header when there is something there. Pure.
func resumeMarker(text string) string {
	if marker := markerOf(strings.TrimPrefix(text, resumeHeader)); marker != "" {
		return marker
	}
	return markerOf(text)
}

// settleWake: the carried messages have entered the conversation.
func (c *Claude) settleWake(r *launchedConversation, key, carried string) {
	var entered []string
	for _, f := range files(carried) {
		if identFromName(filepath.Base(f)) != "" {
			_ = os.Remove(f)
			entered = append(entered, f)
		}
	}
	c.noteEntered(key, entered) // the acknowledgement goes out
	c.lmu.Lock()
	r.bgFailures = 0
	r.succeed()
	c.lmu.Unlock()
	c.TurnSucceeded(r.Key)
}

// settleFailedWake: (C): a wake-up that hits the login is not a failure (neither
// -p fallback, nor outage) — the CLI output says so, or the job state when the
// text did not reach the transcript.
func (c *Claude) settleFailedWake(r *launchedConversation, job string, res bgResume, reason, said string) {
	if LogoutSign(res.output) {
		c.wakeBlockedOnLogin(r, contract.Prefix(res.output, 200))
		return
	}
	if res.fresh == job {
		if detail := c.jobBlockedOnLogin(job, res.start); detail != "" {
			c.wakeBlockedOnLogin(r, detail)
			return
		}
	}
	c.failedWake(r, reason, said)
}

// removeStoppedJob: a stopped job (`claude stop`) stays listed
// (~/.claude/jobs/<job>/) and, as long as it is, `--bg --resume` starts a copy
// under another identifier (CLI 2.1.292, measured); `claude rm <job>` removes
// it — the transcript stays — and the resume then keeps the conversation's
// identifier. Name and model are already re-read (backgroundWake, before).
// Never when a live process carries the key, nor when we cannot tell.
//
// Cause measured on a Windows machine, CLI 2.1.325: `claude rm` of a job whose
// `state.json` is not terminal (`blocked`) goes through Claude Code's background
// service; when the service is off (it stops on its own, "idle 5s with no
// clients"), `rm` does not start it and answers "the background service may be
// restarting" — retrying changes nothing. The service is therefore started if it
// is off (ensureService), before the `rm` and before its single retry. If it
// still fails, the reason is returned and the background wake-up is not attempted:
// it would start as a copy (measured on a Windows machine, CLI 2.1.316); the -p
// turn takes over (`--resume <key> -p` keeps the conversation: measured). Never
// rewrite `state.json` by hand: it is an internal file of the CLI.
func (c *Claude) removeStoppedJob(bin, key, job string) (why, said string) {
	if !jobRe.MatchString(job) || !c.hasPrimitive() || c.aliveInRegistry(key) {
		return "", ""
	}
	if _, err := os.Stat(filepath.Join(c.root, "jobs", job)); err != nil {
		return "", ""
	}
	for trial := 0; ; trial++ {
		c.ensureService(bin, key)
		code, out, errs, err := c.runCLI([]string{bin, "rm", job}, "", nil, 60*time.Second)
		if err == nil && code == 0 {
			c.journal("conversation %s: stopped job %s removed (claude rm) before wake-up", key, job)
			return "", ""
		}
		why = fmt.Sprintf("claude rm %s failed (code %d, %v)", job, code, err)
		said = contract.Prefix(strings.TrimSpace(out+errs), 200)
		c.journal("conversation %s : %s: %s", key, why, contract.JournalCause(said))
		if !retryRm(trial) {
			return why, said
		}
	}
}

// retryRm: after a refused `claude rm` (attempts counted from 0), a single
// retry — the service restarted in the meantime if it had gone off.
func retryRm(trial int) bool { return trial+1 < rmAttempts }

// rmAttempts: the `claude rm` runs on a stopped job before the wake-up, retry
// included.
var rmAttempts = 2

// Starting Claude Code's background service: probed every serviceProbe,
// maxServiceProbe at most (variables: tests shorten them). Measured on a Windows
// machine: reachable in 0.75 s.
var (
	serviceProbe    = 100 * time.Millisecond
	maxServiceProbe = 5 * time.Second
)

// serviceStatus: what `claude daemon status` says about the background service.
type serviceStatus int

const (
	unknownService   serviceStatus = iota // the CLI cannot tell (old, failing): direct `rm`, as before
	serviceReachable                      // "control.sock: reachable"
	stoppedService                        // the CLI answers, the service is not reachable: start it
)

// readServiceState: the standard output of `claude daemon status` (CLI 2.1.325,
// measured on a Windows machine). On: a whole line "control.sock: reachable" —
// "unreachable" contains it, hence the whole line. Off: the first line is "not
// running". Anything else (unknown subcommand: empty stdout; CLI without
// `daemon`; failing command): unknown.
func readServiceState(stdout string, err error) serviceStatus {
	if err != nil {
		return unknownService
	}
	firstOne := true
	for _, l := range strings.Split(stdout, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if firstOne && l == "not running" {
			return stoppedService
		}
		firstOne = false
		if l == "control.sock: reachable" {
			return serviceReachable
		}
	}
	return unknownService
}

// serviceState: `claude daemon status`, read.
func (c *Claude) serviceState(bin string) serviceStatus {
	_, out, _, err := c.runCLI([]string{bin, "daemon", "status"}, "", nil, 10*time.Second)
	return readServiceState(out, err)
}

// ensureService: is Claude Code's background service running? If off:
// `claude daemon run --origin transient`, detached (Linux: its own session,
// outside the connector's control group; Windows: DETACHED_PROCESS |
// CREATE_NEW_PROCESS_GROUP, without a window, outside the scheduled task's job —
// startDetached), then probed until it answers. Nothing is returned: a service
// that does not start lets the `rm` fail as before, with the reason in the log.
func (c *Claude) ensureService(bin, key string) {
	if c.serviceState(bin) != stoppedService {
		return
	}
	d := filepath.Join(c.stateDir, outputsFolder)
	if err := os.MkdirAll(d, 0o700); err != nil {
		c.journal("conversation %s: Claude background service off, not started (%v)", key, err)
		return
	}
	n := fmt.Sprintf("daemon-%d-%d", time.Now().UnixMilli(), resumeNumber.Add(1))
	base := filepath.Join(d, n)
	cmd := c.outsideService([]string{bin, "daemon", "run", "--origin", "transient"}, "odea-claude-"+n)
	if _, err := c.start(cmd, "", BgLaunchEnv(os.Environ(), nil), base+".out", base+".err"); err != nil {
		c.journal("conversation %s: Claude background service off, not started (%v)", key, err)
		return
	}
	start := time.Now()
	for {
		if c.serviceState(bin) == serviceReachable {
			c.journal("conversation %s: Claude background service started before claude rm (reachable in %s)",
				key, time.Since(start).Round(10*time.Millisecond))
			return
		}
		if time.Since(start) >= maxServiceProbe {
			c.journal("conversation %s: Claude background service started but unreachable after %s (output: %s)",
				key, maxServiceProbe, base+".err")
			return
		}
		time.Sleep(serviceProbe)
	}
}

// OnPlanExhausted: plugs in the callback called on an Anthropic 429.
func (c *Claude) OnPlanExhausted(fn func(provider, window string, resumed time.Time, detail string)) {
	c.lmu.Lock()
	c.onPlan = fn
	c.lmu.Unlock()
}

// OutOfCreditSign: does the output or failure reason carry a sign of an
// exhausted Anthropic plan or quota? Pure.
func OutOfCreditSign(output string) bool {
	return contract.HasFailureSign(Tool, contract.MarkRefusal, output)
}

// failedWake: the carried messages go back to waiting, the next attempt waits
// for the pause; on the second failure in a row, the -p fallback.
// `said`: the CLI's own words, sent to Odea; the log sums them up.
func (c *Claude) failedWake(r *launchedConversation, reason, said string) {
	logged := reason
	if said != "" {
		logged += ": " + contract.JournalCause(said)
		reason += " : " + said
	}
	e, a := c.inProgressFolder(r.Key), c.pendingFolder(r.Key)
	for _, f := range files(e) {
		if identFromName(filepath.Base(f)) != "" {
			_ = move(f, filepath.Join(a, filepath.Base(f)))
		}
	}
	c.lmu.Lock()
	r.bgFailures++
	pause := r.recordFailurePause(time.Now())
	r.fail(logged)
	fallbackValue := r.bgFailures >= bgWakeMaxFailures
	if fallbackValue {
		r.printFallback = true
	}
	cb := c.onPlan
	c.lmu.Unlock()
	if cb != nil && OutOfCreditSign(reason) {
		cb("anthropic", "5h", time.Time{}, contract.Prefix(reason, 120))
	}
	if !OutOfCreditSign(reason) {
		c.TurnFailed(r.Key, false, reason)
	}
	c.journal("conversation %s: background wake-up failed (%s); messages requeued, retrying in %s",
		r.Key, logged, pause)
	if fallbackValue {
		c.journal("conversation %s: background wake-up impossible, falling back to -p turn", r.Key)
	}
}

// stopFinishedWake: the job a wake-up has just started for a conversation
// ended in the meantime — the conversation's own job is stopped (`claude stop`,
// as Finish does: it stays listed), a copy is stopped and removed; a failure is
// logged.
func (c *Claude) stopFinishedWake(bin, job, fresh string) {
	switch {
	case fresh == "":
		return
	case fresh != job:
		c.removeCopy(bin, fresh)
		return
	}
	code, out, errs, err := c.runCLI([]string{bin, "stop", job}, "", nil, 60*time.Second)
	if err != nil || code != 0 {
		c.journal("job %s woken after termination: claude stop failed (code %d, %v): %s", job, code, err,
			contract.JournalCause(strings.TrimSpace(out+errs)))
		return
	}
	c.journal("job %s woken after termination: stopped (claude stop)", job)
}

// removeCopy: `claude stop` then `claude rm` of the copied job (never the
// conversation's); a failure is logged, nothing more.
func (c *Claude) removeCopy(bin, job string) {
	if !jobRe.MatchString(job) {
		return
	}
	for _, action := range []string{"stop", "rm"} {
		code, out, errs, err := c.runCLI([]string{bin, action, job}, "", nil, 60*time.Second)
		if err != nil || code != 0 {
			c.journal("copy %s: claude %s failed (code %d, %v): %s", job, action, code, err,
				contract.JournalCause(strings.TrimSpace(out+errs)))
		}
	}
}
