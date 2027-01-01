// Messages of a dead conversation wait on the machine and go in one `claude --resume <key> -p` turn; a conversation spawned by Odea wakes as a background session instead (wake_bg.go).
// Never a spontaneous restart: without a waiting message the conversation stays dead but served.
// A channel that comes back (the conversation reopened by a human) receives what was waiting.
package claude

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/state"
	"odea/connector/internal/tools/turnspine"
)

const watchS = 500 * time.Millisecond

func (c *Claude) pendingFolder(key string) string {
	return filepath.Join(c.stateDir, pendingFolder, state.Safe(key))
}

func (c *Claude) inProgressFolder(key string) string {
	return filepath.Join(c.stateDir, inProgressFolder, state.Safe(key))
}

func files(d string) []string {
	e, err := os.ReadDir(d)
	if err != nil {
		return nil
	}
	var out []string
	for _, x := range e {
		if filepath.Ext(x.Name()) == ".json" {
			out = append(out, filepath.Join(d, x.Name()))
		}
	}
	sort.Strings(out)
	return out
}

func identFromName(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if i := strings.Index(base, "-agora-"); i >= 0 {
		return base[i+len("-agora-"):]
	}
	return ""
}

func pendingMessages(d string) []string {
	var out []string
	for _, f := range files(d) {
		if identFromName(filepath.Base(f)) != "" {
			out = append(out, f)
		}
	}
	return out
}

func already(ident, d string) bool {
	m, _ := filepath.Glob(filepath.Join(d, "*-agora-"+ident+".json"))
	return len(m) > 0
}

func move(de, toPath string) error {
	if err := os.Rename(de, toPath); err == nil {
		return nil
	}
	b, err := os.ReadFile(de)
	if err != nil {
		return err
	}
	if err := os.WriteFile(toPath, b, 0o600); err != nil {
		return err
	}
	return os.Remove(de)
}

func (c *Claude) depositPending(key, text, ident string) (bool, error) {
	if !c.WokenByConnector(key) {
		return false, nil
	}
	if ident == "" {
		h := sha1.Sum([]byte(text))
		ident = fmt.Sprintf("notice-%s-%x", hex.EncodeToString(h[:])[:12], time.Now().UnixMilli())
	}
	ident = state.Safe(ident)
	d := c.pendingFolder(key)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return true, err
	}
	if already(ident, d) || already(ident, c.inProgressFolder(key)) {
		return true, nil
	}
	name := fmt.Sprintf("%013d-agora-%s.json", time.Now().UnixMilli(), ident)
	tmp := filepath.Join(d, "tmp-"+name)
	body, err := compactJSON(struct {
		Content string `json:"content"`
	}{Content: text})
	if err != nil {
		return true, err
	}
	if err := os.WriteFile(tmp, []byte(body), 0o600); err != nil {
		return true, err
	}
	_ = os.Chmod(tmp, 0o600)
	return true, os.Rename(tmp, filepath.Join(d, name))
}

func (l *claudeDelivery) watchOver() {
	t := time.NewTicker(watchS)
	defer t.Stop()
	for {
		l.tool.drive(l)
		select {
		case <-l.stop:
			return
		case <-t.C:
		}
	}
}

// Without a turn, waiting messages and a dead channel make one `--resume` turn carrying them all; a live channel takes them itself (the conversation woke on its own).
// A turn in progress: nothing. Its end reports its messages as delivered, or puts them back to waiting.
func (c *Claude) drive(l *claudeDelivery) {
	c.lmu.Lock()
	r := c.byKey(l.key)
	if r == nil || r.Terminated {
		c.lmu.Unlock()
		return
	}
	pid, start, trial := r.PID, r.Start, r.nextTry
	c.lmu.Unlock()
	if pid != 0 {
		if c.alive(pid, start) {
			return
		}
		c.turnEnd(r)
		c.lmu.Lock()
		trial = r.nextTry
		c.lmu.Unlock()
	}
	msgs := pendingMessages(c.pendingFolder(l.key))
	if len(msgs) == 0 {
		c.lmu.Lock()
		r.succeed()
		c.lmu.Unlock()
		c.TurnSucceeded(l.key)
		return
	}
	c.lmu.Lock()
	r.seeWaiting(time.Now())
	c.lmu.Unlock()
	if time.Now().Before(trial) {
		return
	}
	if ok, err := isChannel(l.path()); err == nil && ok {
		l.drain(msgs)
		return
	}
	c.lmu.Lock()
	bin, folder, mode := r.Binary, r.Folder, r.Mode
	c.lmu.Unlock()
	if !c.folderFound(l.key, r, folder) {
		return
	}
	// Claude logged out on the machine: a wake-up would hit the login and lose its messages, so they stay in the queue, outside the outage count.
	// Their delivery waits for the login; one trial wake-up per logoutProbe checks it.
	if reason := c.logout(); reason != "" {
		if !c.probeAnyway(time.Now()) {
			c.holdForLogout(r, reason, time.Now())
			c.TurnFailed(l.key, false, reason)
			return
		}
		c.journal("conversation %s: %s, trial wake-up", l.key, reason)
	}
	// A live process already carries the conversation (woken in the background, or reopened elsewhere): nothing is started, neither a copy nor a refused turn.
	// Its hook shim re-declares the channel, and the messages are then passed to it.
	if c.aliveInRegistry(l.key) {
		c.noteWake(r, "a process holds the conversation but its messaging channel is not responding")
		return
	}
	if c.globalMCPBlocksWake(l.key, r) {
		return
	}
	if c.backgroundWake(r) {
		c.wakeInBackground(l, r, msgs)
		return
	}
	text, taken := ResumeText(msgs)
	if len(taken) == 0 {
		return
	}
	e := c.inProgressFolder(l.key)
	if err := os.MkdirAll(e, 0o700); err != nil {
		return
	}
	for _, f := range taken {
		_ = move(f, filepath.Join(e, filepath.Base(f)))
	}
	if c.finishedBeforeWake(r, "before claude --resume -p") {
		return
	}
	pid, err := c.resumeTurn(r, ResumeCommand(bin, l.key, mode), folder, text)
	if err != nil {
		c.lmu.Lock()
		r.Output = ""
		c.lmu.Unlock()
		c.turnEnd(r)
		c.noteWake(r, fmt.Sprintf("claude --resume failed (%v)", err))
		c.TurnFailed(l.key, false, fmt.Sprintf("claude --resume failed (%v)", err))
		c.journal("conversation %s: claude --resume failed (%v)", l.key, err)
		return
	}
	c.journal("conversation %s woken: claude --resume, process %d, %d message(s)", l.key, pid, len(taken))
}

// Called with lmu not held. The output goes to a file, read at the end of the turn.
func (c *Claude) resumeTurn(r *launchedConversation, cmd []string, folder, text string) (int, error) {
	c.lmu.Lock()
	env, role, job := r.Env, r.Role, r.Job
	c.lmu.Unlock()
	d := filepath.Join(c.stateDir, outputsFolder)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return 0, err
	}
	n := fmt.Sprintf("%s-%d-%d", job, time.Now().UnixMilli(), resumeNumber.Add(1))
	base := filepath.Join(d, n)
	input := base + ".prompt"
	if err := turnspine.WritePromptAt(input, text); err != nil {
		return 0, err
	}
	// The PID stays that of the turn: systemd-run replaces itself with the command.
	pid, err := c.start(c.outsideService(cmd, "odea-claude-"+n), folder, LaunchEnv(os.Environ(), env, role), input, base+".json", base+".err")
	// The started turn keeps its own handle: removed at once where the system allows it, else at the turn's end.
	_ = os.Remove(input)
	if err != nil {
		return 0, err
	}
	start, _ := c.machine.ProcessStart(pid)
	c.lmu.Lock()
	r.PID, r.Start, r.Output = pid, start, base+".json"
	r.turnAt = time.Now() // the ⏳ line says "since"
	// The no-attempt delay restarts from what the watch sees after this turn, not before: a turn can last, as a background task holds `claude -p` open.
	r.seenSince = time.Time{}
	c.persist()
	c.lmu.Unlock()
	return pid, nil
}

func (c *Claude) turnEnd(r *launchedConversation) {
	c.lmu.Lock()
	output := r.Output
	c.lmu.Unlock()
	if output != "" {
		_ = os.Remove(strings.TrimSuffix(output, ".json") + ".prompt")
	}
	b, _ := os.ReadFile(output)
	ok := TurnSucceeded(b)
	e, a := c.inProgressFolder(r.Key), c.pendingFolder(r.Key)
	var entered []string
	for _, f := range files(e) {
		if identFromName(filepath.Base(f)) == "" {
			continue
		}
		if ok {
			_ = os.Remove(f)
			entered = append(entered, f)
			continue
		}
		_ = move(f, filepath.Join(a, filepath.Base(f)))
	}
	c.noteEntered(r.Key, entered)
	// A turn that hits the login is not an outage of the conversation: the machine is noted as logged out.
	errs := ""
	if !ok && output != "" {
		errs = errorsExcerpt(strings.TrimSuffix(output, ".json")+".err", b)
	}
	login := !ok && (LogoutSign(errs) || LogoutSign(string(b)))
	if login {
		c.noteFailedLogin()
	}
	c.lmu.Lock()
	var pause time.Duration
	if !ok {
		if login {
			pause = failurePauseMin
			r.nextTry = time.Now().Add(pause)
			r.wakeReason, r.failingSince, r.seenSince = LoggedOutReason, time.Time{}, time.Now()
		} else {
			pause = r.recordFailurePause(time.Now())
			if output != "" {
				r.fail("claude --resume -p turn failed: " + contract.JournalCause(errs))
			}
		}
	} else {
		r.succeed()
	}
	r.PID, r.Start, r.turnAt = 0, "", time.Time{}
	cb := c.onPlan
	c.persist()
	c.lmu.Unlock()
	if !ok {
		c.journal("resume turn %s for conversation %s failed: %s; messages requeued, retrying in %s",
			output, r.Key, contract.JournalCause(errs), pause)
		outOfCredit := output != "" && (OutOfCreditSign(errs) || OutOfCreditSign(string(b)))
		if cb != nil && outOfCredit {
			detail := errs
			if !OutOfCreditSign(detail) {
				detail = " : " + strings.Join(strings.Fields(string(b)), " ")
			}
			cb("anthropic", "5h", time.Time{}, contract.Prefix("claude --resume -p turn failed"+detail, 120))
		}
		switch {
		case login:
			c.TurnFailed(r.Key, false, LoggedOutReason+errs)
		case output != "" && !outOfCredit:
			c.TurnFailed(r.Key, false, "claude --resume -p turn failed"+errs)
		}
	} else {
		c.TurnSucceeded(r.Key)
	}
}

// Waiting messages go through the returned channel one by one; at the first failure, stop: the resume turn takes the rest.
func (l *claudeDelivery) drain(msgs []string) {
	for _, f := range msgs {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var env struct {
			Content string `json:"content"`
		}
		if json.Unmarshal(b, &env) != nil || env.Content == "" {
			_ = os.Remove(f) // not a message: it will not go in a turn either
			continue
		}
		if err := l.writeToChannel(env.Content); err != nil {
			return
		}
		_ = os.Remove(f)
		l.tool.noteEntered(l.key, []string{f})
	}
}

// The proof is the queue-operation line Claude Code writes to the transcript when it receives the message.
// Without a possible attestation nothing is written: Claude Code would hold the message for approval, and the drop would be counted for a message that never enters the conversation.
func (l *claudeDelivery) writeToChannel(text string) error {
	l.mu.Lock()
	path, token, mode := l.socket, l.effectiveToken(), l.mode
	l.mu.Unlock()
	if mode == "" {
		if mode = l.tool.knownMode(l.key); mode != "" {
			l.mu.Lock()
			l.mode = mode // learned: the next drops will not go back over it
			l.mu.Unlock()
		} else {
			return errUnknownMode
		}
	}
	marker := markerOf(text)
	var before map[string]int64
	if marker != "" {
		// Sizes are taken before writing: the proof is read in what the conversation adds after them.
		// A retried drop then does not see the line of its previous attempt again.
		before = transcriptSizes(l.tool.transcriptPaths(l.key))
	}
	channel, err := openChannel(path)
	if err != nil {
		return err
	}
	defer channel.Close()
	_ = channel.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := channel.Write(DeliveryLines(text, token, mode)); err != nil {
		return err
	}
	if !endWrite(channel) {
		return nil
	}
	_ = channel.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, _ = io.Copy(io.Discard, channel) // to the end, or the timeout (not an error)
	if marker == "" || len(before) == 0 {
		return nil
	}
	return l.waitProof(before, marker)
}

func transcriptSizes(paths []string) map[string]int64 {
	out := map[string]int64{}
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil {
			out[p] = st.Size()
		}
	}
	return out
}

// The queue-operation line usually appears within a second of the write, even mid-turn (absorbed_mid_turn), but not always.
// Past the first window, the check goes on for a bounded recheck over every transcript of the conversation, before the delivery is called unconfirmed.
var (
	confirmationStep        = 50 * time.Millisecond
	confirmationTimeout     = 2 * time.Second
	confirmationRecheckStep = 250 * time.Millisecond
	confirmationRecheck     = 8 * time.Second
)

// Without the marker at the end of the bounded recheck, the message is not counted as dropped: it will be retried.
func (l *claudeDelivery) waitProof(before map[string]int64, marker string) error {
	found := func(paths []string) bool {
		for _, p := range paths {
			if tail, err := fileTail(p, before[p]); err == nil && strings.Contains(tail, marker) {
				return true // a file absent at the write is read from its start
			}
		}
		return false
	}
	known := make([]string, 0, len(before))
	for p := range before {
		known = append(known, p)
	}
	end := time.Now().Add(confirmationTimeout)
	for {
		if found(known) {
			return nil
		}
		if !time.Now().Before(end) {
			break
		}
		time.Sleep(confirmationStep)
	}
	end = time.Now().Add(confirmationRecheck)
	for {
		if found(l.tool.transcriptPaths(l.key)) {
			l.tool.journal("delivery to conversation %s confirmed on recheck", l.key)
			return nil
		}
		if !time.Now().Before(end) {
			return &confirmationError{marker: marker}
		}
		time.Sleep(confirmationRecheckStep)
	}
}

func waitMarker(path string, since int64, marker string, timeout time.Duration) error {
	end := time.Now().Add(timeout)
	for {
		if tail, err := fileTail(path, since); err == nil && strings.Contains(tail, marker) {
			return nil
		}
		if !time.Now().Before(end) {
			return &confirmationError{marker: marker}
		}
		time.Sleep(confirmationStep)
	}
}

func fileTail(path string, since int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Seek(since, 0); err != nil {
		return "", err
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// The marker is printable ASCII without quote or backslash: it reads the same on the socket (pyjson.DumpsAscii) and in the transcript.
// Non-ASCII differs on both sides (escaped on the wire, raw in the transcript), so it is excluded.
func markerOf(text string) string {
	const (
		minLength = 16
		maxLength = 48
	)
	start := -1
	for i := 0; i <= len(text); i++ {
		if i < len(text) {
			if c := text[i]; c >= 0x20 && c <= 0x7e && c != '"' && c != '\\' {
				if start < 0 {
					start = i
				}
				if i-start+1 == maxLength {
					return text[start : i+1]
				}
				continue
			}
		}
		if start >= 0 {
			if i-start >= minLength {
				return text[start:i]
			}
			start = -1
		}
	}
	return ""
}

func (l *claudeDelivery) path() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.socket
}
