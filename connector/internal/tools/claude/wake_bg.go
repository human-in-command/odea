// The background wake-up does not need Remote Control (measured on CLI 2.1.312: same job, conversation alive after the turn), and RC sends notifications to the phone.
// Hook-linked conversations stay on the -p turn (wake.go): moving them would change their home and risk a copy.
// After two failed background wake-ups in a row, the conversation falls back to -p: delivery never regresses.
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

// Tests shorten it.
var wakeProofTimeout = 30 * time.Second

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

// Called with lmu held. Re-reads the name and model from the CLI's job state (`state.json`).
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

// Success needs exit code 0, the conversation's own job (not a copy), and the text seen in the transcript.
// Otherwise the messages go back to waiting; on the second failure in a row the conversation falls back to the -p turn.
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
	// An end that arrived during the start: the woken job is stopped here and its messages discarded.
	// Finish marks the end before its `claude stop`, which may have run before the CLI restarted the job.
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
	// The text can be in the transcript while the task has stopped at once on the login: the messages then go back to the queue.
	if detail := c.jobBlockedOnLogin(job.id, res.start); detail != "" {
		c.wakeBlockedOnLogin(r, detail)
		return
	}
	c.settleWake(r, l.key, carried)
	c.journal("conversation %s woken in background: claude --bg --resume, job %s, %q, %d message(s)",
		l.key, job.id, job.name, len(taken))
}

func (c *Claude) postponeForMissingTranscript(key string, r *launchedConversation) {
	c.lmu.Lock()
	r.nextTry = time.Now().Add(wakeTranscriptMissing)
	r.fail("conversation transcript not found (purged?)")
	c.lmu.Unlock()
	c.journal("conversation %s: transcript missing (purged?), wake-up impossible; messages kept, retrying in %s",
		key, wakeTranscriptMissing)
}

func takeInProgress(folder string, taken []string) bool {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return false
	}
	for _, f := range taken {
		_ = move(f, filepath.Join(folder, filepath.Base(f)))
	}
	return true
}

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

// The stopped job is still listed, and `--bg --resume` would start a copy: it must be removed first.
// A refused `rm` stays refused durably (measured on Windows: three refusals in a row), so the wake-up goes straight to the -p turn, which resumes by key without `rm`.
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

type bgResume struct {
	start  time.Time
	code   int
	output string
	fresh  string
	err    error
}

func (c *Claude) resumeInBackground(key string, job wakeSettings, text string) bgResume {
	start := time.Now()
	unit := fmt.Sprintf("odea-claude-%s-%d-%d", job.id, time.Now().UnixMilli(), resumeNumber.Add(1))
	cmd := c.outsideService(BgResumeCommand(job.bin, key, job.mode, job.name, job.model, job.effort, job.isolation, job.promptCacheTTL), unit)
	file, err := c.writeText(text)
	if err != nil {
		return bgResume{start: start, err: err, output: err.Error()}
	}
	defer file.Remove()
	code, out, errs, err := c.runOn(cmd, job.folder, BgLaunchEnv(os.Environ(), job.env), file.Path, bgWakeTimeout)
	output := strings.TrimSpace(out + errs)
	return bgResume{start: start, code: code, output: output, fresh: ReadBgJob(output), err: err}
}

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

func resumeFailure(res bgResume) (reason, said string) {
	switch {
	case res.err != nil:
		return "claude --bg --resume : " + ErrorName(res.err), contract.Prefix(res.output, 300)
	case res.code != 0 || res.fresh == "":
		return fmt.Sprintf("claude --bg --resume (code %d)", res.code), contract.Prefix(res.output, 300)
	}
	return "", ""
}

func resumeMarker(text string) string {
	if marker := markerOf(strings.TrimPrefix(text, resumeHeader)); marker != "" {
		return marker
	}
	return markerOf(text)
}

func (c *Claude) settleWake(r *launchedConversation, key, carried string) {
	var entered []string
	for _, f := range files(carried) {
		if identFromName(filepath.Base(f)) != "" {
			_ = os.Remove(f)
			entered = append(entered, f)
		}
	}
	c.noteEntered(key, entered)
	c.lmu.Lock()
	r.bgFailures = 0
	r.succeed()
	c.lmu.Unlock()
	c.TurnSucceeded(r.Key)
}

// A wake-up that hits the login is not a failure: no -p fallback, no outage.
// The CLI output says so, or the job state when the text did not reach the transcript.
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

// A stopped job stays listed, and `--bg --resume` would start a copy under another identifier (CLI 2.1.292): `claude rm` removes it, the transcript stays.
// `rm` answers "the background service may be restarting" when the service stopped on its own: the service is started first (ensureService). If it still fails, there is no background attempt: it would start a copy.
// Never rewrite `state.json` by hand: it is an internal file of the CLI.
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

func retryRm(trial int) bool { return trial+1 < rmAttempts }

var rmAttempts = 2

// Tests shorten the probe timings. Measured on Windows: the service is reachable in 0.75 s.
var (
	serviceProbe    = 100 * time.Millisecond
	maxServiceProbe = 5 * time.Second
)

type serviceStatus int

const (
	unknownService serviceStatus = iota // the CLI cannot tell (old, failing): direct `rm`, as before
	serviceReachable
	stoppedService // the CLI answers, the service is not reachable: start it
)

// The state is read from the CLI's output (CLI 2.1.325, measured on Windows).
// "control.sock: reachable" must match a whole line, since "unreachable" contains it. Unknown output (old CLI, failing command) is unknown.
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

func (c *Claude) serviceState(bin string) serviceStatus {
	_, out, _, err := c.runCLI([]string{bin, "daemon", "status"}, "", nil, 10*time.Second)
	return readServiceState(out, err)
}

// Starts the background service detached (see startDetached): outside the connector's group and, on Windows, outside the scheduled task's job.
// Nothing is returned: a service that does not start lets the `rm` fail as before, with the reason in the log.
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
	if _, err := c.start(cmd, "", BgLaunchEnv(os.Environ(), nil), "", base+".out", base+".err"); err != nil {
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

func (c *Claude) OnPlanExhausted(fn func(provider, window string, resumed time.Time, detail string)) {
	c.lmu.Lock()
	c.onPlan = fn
	c.lmu.Unlock()
}

func OutOfCreditSign(output string) bool {
	return contract.HasFailureSign(Tool, contract.MarkRefusal, output)
}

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

// Removes only the copied job, never the conversation's own.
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
