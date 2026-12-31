// Only conversations in this table are woken: one outside it (desktop, driven remotely) is never touched; its "process not found" refusal concerns it alone.
// Mirrors `zcode-lancees.json` (see tools/zcode/launch.go).
package claude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

const (
	launchedFile     = "claude-lancees.json"
	pendingFolder    = "claude-attente"
	inProgressFolder = "claude-encours"
	outputsFolder    = "claude-sorties"
	failurePauseMin  = 30 * time.Second
	failurePauseMax  = 10 * time.Minute
	forgetAfter      = 7 * 24 * time.Hour
	resumeHeader     = "Odea messages received while you were idle (reply in their thread):"
)

func nextFailurePause(failures int) time.Duration {
	d := failurePauseMin
	for i := 1; i < failures && d < failurePauseMax; i++ {
		d *= 2
		if d > failurePauseMax {
			return failurePauseMax
		}
	}
	return d
}

// promptMax: a command line argument stays under 128 KiB (Linux); on Windows the whole line holds
// 32,767 UTF-16 characters (process_windows.go reduces it).
var promptMax = 100 * 1024

var resumeNumber atomic.Int64

// PID/Start are the resume turn in progress only (0: none), never the original process: a `--bg` job
// may be driven remotely and does not concern the connector.
type launchedConversation struct {
	Job        string            `json:"job"`
	Key        string            `json:"key,omitempty"`
	Folder     string            `json:"folder"`
	Binary     string            `json:"binary"`
	Mode       string            `json:"mode,omitempty"`
	SeenMode   bool              `json:"seen_mode,omitempty"` // the mode is a fact (spawn, attested signal), not the resume default
	Role       string            `json:"role,omitempty"`
	Repository string            `json:"repository,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	PID        int               `json:"pid,omitempty"`
	Start      string            `json:"start,omitempty"`
	Output     string            `json:"output,omitempty"`
	Terminated bool              `json:"terminated,omitempty"`
	LaunchedAt float64           `json:"launched_at"`
	// For an entry from before this option, re-read from ~/.claude/jobs/<job>/state.json.
	Name          string `json:"name,omitempty"`
	RemoteControl bool   `json:"remote_control,omitempty"`
	Model         string `json:"model,omitempty"`
	Reasoning     string `json:"reasoning,omitempty"`
	// Empty: an entry from before this option, spawned under the former regime (worktree).
	Isolation      string `json:"isolation,omitempty"`
	PromptCacheTTL string `json:"prompt_cache_ttl,omitempty"`

	nextTry       time.Time
	wakeFailures  int
	bgFailures    int
	printFallback bool // two failures: the wake-up falls back to the -p turn
	wakeReason    string
	failingSince  time.Time
	seenSince     time.Time
	turnAt        time.Time
	// Processes that carried the conversation when Odea ended it: never taken for a resume.
	endPIDs map[int]string
}

// Caller holds lmu.
func (r *launchedConversation) recordFailurePause(now time.Time) time.Duration {
	r.wakeFailures++
	pause := nextFailurePause(r.wakeFailures)
	r.nextTry = now.Add(pause)
	return pause
}

func newJob() string {
	return fmt.Sprintf("claude-%d-%d", time.Now().UnixMilli(), resumeNumber.Add(1))
}

func (c *Claude) launchedPath() string { return filepath.Join(c.stateDir, launchedFile) }

func (c *Claude) loadLaunched() {
	c.launchedList = map[string]*launchedConversation{}
	b, err := os.ReadFile(c.launchedPath())
	if err != nil {
		return
	}
	var l []*launchedConversation
	if state.Unmarshal(b, &l) != nil {
		return
	}
	threshold := float64(time.Now().Add(-forgetAfter).Unix())
	for _, r := range l {
		if r == nil || r.Job == "" {
			continue
		}
		if r.Terminated && r.LaunchedAt < threshold {
			c.erase(r.Key) // its waiting messages will no longer go out
			continue
		}
		c.launchedList[r.Job] = r
	}
}

// Caller holds lmu.
func (c *Claude) persist() {
	l := make([]*launchedConversation, 0, len(c.launchedList))
	for _, r := range c.launchedList {
		l = append(l, r)
	}
	sort.Slice(l, func(i, j int) bool { return l[i].LaunchedAt < l[j].LaunchedAt })
	b, err := json.MarshalIndent(l, "", " ")
	if err != nil {
		return
	}
	_ = machine.WriteAtomic(c.launchedPath(), b, 0o600)
}

// Caller holds lmu.
func (c *Claude) byKey(key string) *launchedConversation {
	if key == "" {
		return nil
	}
	for _, r := range c.launchedList {
		if r.Key == key {
			return r
		}
	}
	return nil
}

func (c *Claude) launchedByKey(key string) *launchedConversation {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	return c.byKey(key)
}

// Finish has already marked the end (markJobEnd): this is called only for a new end.
func (c *Claude) terminateConversation(job string) {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	r := c.launchedList[job]
	if r == nil {
		return
	}
	r.Terminated = true
	c.persist()
	key := r.Key
	c.journal("conversation %s ended: no more wake-ups", key)
	c.erase(key)
}

// Marked before `claude stop`: the wake-up re-checks the mark just before it starts.
func (c *Claude) markJobEnd(job string) (cancel func(), fresh bool) {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	r := c.launchedList[job]
	if r == nil {
		return func() {}, true
	}
	if r.Terminated {
		return func() {}, false
	}
	r.Terminated = true
	c.persist()
	return func() {
		c.lmu.Lock()
		defer c.lmu.Unlock()
		r.Terminated = false
		c.persist()
	}, true
}

func (c *Claude) finishedBeforeWake(r *launchedConversation, step string) bool {
	if !c.isFinished(r) {
		return false
	}
	_ = os.RemoveAll(c.inProgressFolder(r.Key))
	c.journal("conversation %s ended by Odea during wake-up (%s): no wake-up, messages discarded", r.Key, step)
	return true
}

func (c *Claude) stoppableLaunched(job string) error {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	r := c.launchedList[job]
	if r == nil {
		return contract.NewRefusal("job %s unknown to connector spawn table: nothing stopped", job)
	}
	if r.Terminated {
		return contract.NewRefusal("job %s already stopped", job)
	}
	return nil
}

// Best effort, with lmu held or not.
func (c *Claude) erase(key string) {
	if key == "" {
		return
	}
	_ = os.RemoveAll(c.pendingFolder(key))
	_ = os.RemoveAll(c.inProgressFolder(key))
}

// The session key is read from `claude agents`: without it the conversation cannot be woken.
func (c *Claude) recordLaunched(job, key string, d contract.Launch, binary string) {
	if key == "" {
		return
	}
	c.lmu.Lock()
	defer c.lmu.Unlock()
	if c.byKey(key) != nil {
		return
	}
	r := &launchedConversation{Job: job, Key: key, Folder: d.Folder, Binary: binary, Mode: d.Permission,
		SeenMode: true, Role: d.Role, Repository: d.Repository, Env: d.Env, LaunchedAt: float64(time.Now().Unix()),
		Name: d.Name, RemoteControl: d.RemoteControl, Model: d.Model,
		Reasoning: d.Reasoning, Isolation: d.Isolation, PromptCacheTTL: normalizePromptCacheTTL(d.PromptCacheTTL)}
	if r.Isolation != "worktree" {
		r.Isolation = "aucune"
	}
	c.launchedList[job] = r
	c.persist()
	c.journal("conversation %s spawned (%s): wakeable via claude --resume", key, job)
}

func (c *Claude) alive(pid int, start string) bool {
	if pid <= 1 {
		return false
	}
	v, err := c.machine.ProcessAlive(pid, start)
	return err == nil && v
}
