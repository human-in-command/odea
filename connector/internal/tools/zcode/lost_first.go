package zcode

// A first turn cut by a restart must not freeze the conversation. When the engine that carried it is observed DEAD (never on a mere
// absence of watcher), the welcome instruction kept on disk goes back into the box and the conversation resumes.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

const scopePrefix = "odea-zcode-"

func (z *ZCode) instructionPath(key string) string {
	return filepath.Join(z.stateDir, instructionsFolder, state.Safe(key))
}

// The instruction goes to disk (0600, atomic) before the first turn: a restart that cuts the turn would lose it.
// A failed write is logged and blocks nothing.
func (z *ZCode) keepInstruction(key, instruction string) {
	if key == "" || z.stateDir == "" {
		return
	}
	if err := os.MkdirAll(filepath.Join(z.stateDir, instructionsFolder), 0o700); err == nil {
		if err = machine.WriteAtomic(z.instructionPath(key), []byte(instruction), 0o600); err == nil {
			return
		}
	}
	z.journal("conversation %s: welcome instruction not saved to disk — a connector restart during the first turn would lose it", key)
}

func (z *ZCode) forgetInstruction(key string) {
	if key != "" && z.stateDir != "" {
		_ = os.Remove(z.instructionPath(key))
	}
}

// An engine with no readable pid or start time is not noted: recoverLostFirst then judges from the local database.
func (z *ZCode) noteFirstEngine(r *launchedConversation, mt *heldEngine) {
	p, ok := mt.m.(interface{ PID() int })
	if !ok || p.PID() <= 0 {
		return
	}
	pid := p.PID()
	start, _ := z.machine.ProcessStart(pid)
	if start == "" {
		return
	}
	z.lmu.Lock()
	r.FirstPID, r.FirstStart = pid, start
	z.persist()
	z.lmu.Unlock()
}

// lostFirstMessage: what the conversation receives when its first turn was cut
// and no instruction was kept (conversations spawned before this fix).
const lostFirstMessage = "Your first turn was interrupted by a connector restart (update), " +
	"and your welcome instruction was not saved. Check your threads (odea threads, then odea read <thread>): " +
	"your brief is there. Resume your task from where it left off, and mention in your thread that you were interrupted."

func (z *ZCode) liveEngineOf(folder string) bool {
	z.holding.mu.Lock()
	defer z.holding.mu.Unlock()
	mt := z.holding.byFolder[folder]
	return mt != nil && mt.m.Alive()
}

// Lost when the engine that carried it is observed dead (pid + start time). With an unknown identity (entry from before this fix):
// lost if the ZCode database says 'not in a turn'. An engine still alive keeps its turn: the flag stays.
func (z *ZCode) lostFirst(key string, pid int, start string) (bool, string) {
	if pid > 0 && start != "" {
		if z.sameEngineAlive(pid, start) {
			return false, "the engine (pid " + strconv.Itoa(pid) + ") holding it is still alive and not readopted: " +
				"conversation waiting for this engine to exit"
		}
		return true, ""
	}
	if m, _ := z.metric(&contract.LocalSession{Tool: Tool, Key: key}); m != nil && m.WithTr && m.InTurn {
		return false, "unknown engine identity and ZCode database still shows the session mid-turn: " +
			"conversation waiting"
	}
	return true, ""
}

// The lost first turn is lowered, and its instruction (failing that, a resume message) goes back into the box for the next wake-up.
func (z *ZCode) recoverLostFirst(r *launchedConversation) bool {
	z.lmu.Lock()
	if !r.FirstInFlight || r.followedFirst || r.Terminated || r.Abandoned || r.Key == "" {
		z.lmu.Unlock()
		return false
	}
	key, job, pid, start, warned := r.Key, r.Job, r.FirstPID, r.FirstStart, r.firstWarned
	z.lmu.Unlock()
	lost, whyNot := z.lostFirst(key, pid, start)
	if !lost {
		if !warned {
			z.lmu.Lock()
			r.firstWarned = true
			z.lmu.Unlock()
			z.journal("conversation %s: unwatched first turn — %s", key, whyNot)
		}
		return false
	}
	z.lmu.Lock()
	if !r.FirstInFlight || r.followedFirst {
		z.lmu.Unlock()
		return false
	}
	r.FirstInFlight = false
	r.FirstPID, r.FirstStart, r.firstWarned = 0, "", false
	z.persist()
	z.lmu.Unlock()
	text, why := lostFirstMessage,
		"first turn lost on connector restart (instruction not saved: recovery message)"
	if b, err := os.ReadFile(z.instructionPath(key)); err == nil && strings.TrimSpace(string(b)) != "" {
		text = "Recovery: your first turn was interrupted by a connector restart. " +
			"Here is your welcome instruction.\n\n" + string(b)
		why = "first turn lost on connector restart (saved instruction redeposited)"
	}
	z.depositInstruction(key, job, text, why)
	z.forgetInstruction(key)
	return true
}

func (z *ZCode) recoverLostFirsts() {
	z.lmu.Lock()
	var candidates []*launchedConversation
	for _, r := range z.launchedList {
		if r.FirstInFlight && !r.followedFirst && !r.Terminated && !r.Abandoned {
			candidates = append(candidates, r)
		}
	}
	z.lmu.Unlock()
	for _, r := range candidates {
		z.recoverLostFirst(r)
	}
}
