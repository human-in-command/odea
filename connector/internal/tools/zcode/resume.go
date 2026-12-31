package zcode

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"odea/connector/internal/contract"
)

var _ contract.ResumesTurns = (*ZCode)(nil)

// Runs before the deliverer judges the pollings. Identity is pid alive AND the same
// start time: a recycled pid is another process.
func (z *ZCode) ResumeTurns() {
	registry := z.readEngines()
	for folder, ev := range registry {
		if ev == nil || ev.PID <= 0 {
			z.removeEngine(folder)
			continue
		}
		z.adoptEngine(folder, ev)
	}
	z.holdsFallout()
	z.recoverLostFirsts()
}

// Watch the turns BEFORE the replayed stream goes through them: ends that arrived
// meanwhile sit in the relay buffer. The persisted holding stays true for those held
// at death, false for those in error pause (they resume through startHold).
func (z *ZCode) adoptEngine(folder string, ev *persistedEngine) bool {
	alive, _ := z.machine.ProcessAlive(ev.PID, ev.Start)
	if !alive {
		z.journal("engine for %s assumed dead (relay %d exited): will resume on first wake-up", folder, ev.PID)
		z.removeEngine(folder)
		return false
	}
	cut := func() { z.cutRelay(folder, ev.PID, ev.Start) }
	cfg := z.engineConfig(folder)
	cfg.ErrorsFile = ev.Errors
	// A connection failure does not mean a dead relay (slow banner on a loaded machine):
	// cutting would kill a healthy engine, turn included. Cut only after the last attempt.
	var c *Client
	var banner relayBanner
	var err error
	for trial := 1; ; trial++ {
		c, banner, err = Plug(cfg, ev.Socket, cut)
		if err == nil {
			break
		}
		if trial >= 3 {
			break
		}
		z.journal("connecting to relay for %s: attempt %d/3 failed (%v)", folder, trial, err)
		time.Sleep(time.Second)
		if v, _ := z.machine.ProcessAlive(ev.PID, ev.Start); !v {
			err = fmt.Errorf("relay %d exited between attempts", ev.PID)
			break
		}
	}
	if err != nil {
		z.journal("engine for %s considered dead (socket %s: %v)", folder, ev.Socket, err)
		cut()
		z.removeEngine(folder)
		return false
	}
	if banner.PID != ev.PID || banner.Start != ev.Start ||
		!z.sameEngineAlive(banner.Engine.PID, banner.Engine.Start) {
		c.Close()
		z.journal("engine for %s considered dead (socket %s belongs to another relay or an exited engine)", folder, ev.Socket)
		z.removeEngine(folder)
		return false
	}
	z.lmu.Lock()
	var aliveList, deadOnes []*launchedConversation
	for _, r := range z.launchedList {
		if r.Folder != folder {
			continue
		}
		if r.Terminated {
			deadOnes = append(deadOnes, r)
		} else {
			aliveList = append(aliveList, r)
		}
	}
	z.lmu.Unlock()
	for _, r := range deadOnes {
		if r.Key != "" {
			_, _ = c.Call(context.Background(), "session/close", sessionIDParams{SessionID: r.Key})
		}
	}
	if len(aliveList) == 0 {
		c.Close()
		z.removeEngine(folder)
		z.journal("engine for %s stopped on resume: no live conversations left", folder)
		return false
	}
	mt := &heldEngine{m: c, ends: map[string]chan string{}, detached: true}
	inFlight := 0
	for _, r := range aliveList {
		z.noteEngineScope(r, mt)
		z.lmu.Lock()
		ongoing, first := len(r.Ongoing) > 0, r.FirstInFlight
		z.lmu.Unlock()
		if !ongoing && !first {
			continue
		}
		ch := make(chan string, 1)
		mt.ends[r.Key] = ch
		if first {
			z.lmu.Lock()
			r.followedFirst = true
			z.lmu.Unlock()
		}
		z.followedSet.Add(1)
		go func() {
			defer z.followedSet.Done()
			z.followAdoptedTurn(r, mt, ch)
		}()
		inFlight++
	}
	z.holding.mu.Lock()
	if z.holding.byFolder == nil {
		z.holding.byFolder = map[string]*heldEngine{}
	}
	z.holding.byFolder[folder] = mt
	z.holding.mu.Unlock()
	go mt.follow()
	z.journal("engine for %s readopted (relay %d, engine %d) — %d in-flight turn(s) resumed",
		folder, ev.PID, banner.Engine.PID, inFlight)
	return true
}

func (z *ZCode) sameEngineAlive(pid int, start string) bool {
	if pid <= 0 || start == "" {
		return false
	}
	v, err := z.machine.ProcessAlive(pid, start)
	if err != nil || !v {
		return false
	}
	seen, _ := z.machine.ProcessStart(pid)
	return seen != "" && seen == start
}

// Held conversations whose engine was not re-adopted fall back: the holding is redone
// on the first wake-up (resume and subscription in a new engine).
func (z *ZCode) holdsFallout() {
	z.holding.mu.Lock()
	adoptedSet := make(map[string]bool, len(z.holding.byFolder))
	for folder := range z.holding.byFolder {
		adoptedSet[folder] = true
	}
	z.holding.mu.Unlock()
	toggle := false
	z.lmu.Lock()
	for _, r := range z.launchedList {
		if r.Hold && !adoptedSet[r.Folder] {
			r.Hold = false
			toggle = true
		}
	}
	if toggle {
		z.persist()
	}
	z.lmu.Unlock()
}

func (z *ZCode) engineConfig(folder string) SentinelConfig {
	return SentinelConfig{
		Binary: z.Binary(), Folder: folder,
		Builtin: computerBuiltin(), Personal: computerPersonal(),
		Auth:        accountAuthentication,
		Journal:     func(s string) { z.journal("%s", s) },
		CallTimeout: 45 * time.Second,
	}
}

// After attenteAdoption without news, the database decides: "not in a turn" means the
// end will not come; "in a turn" means waiting on, as for any turn (10 to 40 minutes).
func (z *ZCode) waitVerdict(r *launchedConversation, mt *heldEngine, ch chan string) (string, bool) {
	for {
		select {
		case verdict := <-ch:
			return verdict, mt.m.Alive()
		case <-time.After(time.Duration(adoptionTimeout.Load())):
			if !mt.m.Alive() {
				return "", false
			}
			if m, _ := z.metric(&contract.LocalSession{Tool: Tool, Key: r.Key}); !(m.WithTr && m.InTurn) {
				return "", true
			}
		}
	}
}

// Engine gone or trace lost: the messages go back to the box for the next wake-up.
// Failure: the turn.failed payload (the engine's "retryable") goes through holdFailure.
func (z *ZCode) followAdoptedTurn(r *launchedConversation, mt *heldEngine, ch chan string) {
	verdict, liveEngine := z.waitVerdict(r, mt, ch)
	z.lmu.Lock()
	key, ongoing, first := r.Key, append([]string(nil), r.Ongoing...), r.FirstInFlight
	r.Ongoing = nil
	r.FirstInFlight, r.followedFirst = false, false
	r.FirstPID, r.FirstStart = 0, ""
	finished := r.Terminated
	z.lmu.Unlock()
	d := z.inProgressFolder(key)
	unread, read := z.mailboxPaths(key)
	if verdict == "ok" {
		// The end event is the truth: the engine may die right after emitting it; the turn
		// is returned all the same.
		for _, name := range ongoing {
			_ = move(filepath.Join(d, name), filepath.Join(read, name))
		}
		z.lmu.Lock()
		r.Turns++
		r.resumeAttempts, r.busySince = 0, time.Time{}
		z.persist()
		z.lmu.Unlock()
		if first {
			z.journal("held conversation %s: readopted first turn completed", key)
		} else {
			z.journal("held conversation %s: readopted turn completed (%d message(s))", key, len(ongoing))
		}
		return
	}
	for _, name := range ongoing {
		_ = move(filepath.Join(d, name), filepath.Join(unread, name))
	}
	z.lmu.Lock()
	z.persist()
	z.lmu.Unlock()
	if finished {
		return
	}
	if verdict == "" {
		z.journal("held conversation %s: in-flight turn left no output (engine alive: %v) — %d message(s) returned to mailbox, wake-up will retry",
			key, liveEngine, len(ongoing))
		return
	}
	payload := json.RawMessage(strings.TrimPrefix(verdict, "echec "))
	if first {
		// The welcome instruction died with the vanished connector: nothing re-drops it.
		// The conversation waits for a message, logged.
		z.journal("held conversation %s: readopted first turn failed — welcome instruction lost with previous connector", key)
		if !z.GaveUpOnModelGone(key, true, (&errTurn{payload: payload}).Error()) {
			z.TurnFailed(key, true, (&errTurn{payload: payload}).Error())
		}
		return
	}
	z.holdFailure(r, "readopted turn", &errTurn{payload: payload})
}

func (z *ZCode) mailboxPaths(key string) (string, string) {
	box := filepath.Join(z.mailboxes, key)
	return filepath.Join(box, "unread"), filepath.Join(box, "read")
}
