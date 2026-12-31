package codex

// A message is handed over once. Daemon unreachable or incomplete: the letter waits in the session's box,
// collected by the Stop hook or poured back when the daemon returns. Without a daemon the session counts as alive.

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/state"
	"odea/connector/internal/tools/turnspine"
)

const watchPeriod = 2 * time.Second

type codexDelivery struct {
	tool    *Codex
	key     string
	mailbox string
	lock    contract.Lock

	mu         sync.Mutex
	sid        int64
	handed     map[string]bool
	lane       string
	stop       chan struct{}
	stoppedOne bool
	held       string
	heldTimes  int
	heldUntil  time.Time
}

func (c *Codex) DeliverCondition(s *contract.LocalSession) string {
	if s != nil && c.deliveries.De(s) != nil {
		return ""
	}
	return "no deliverer: session is handed over to the connector on its first turn (SessionStart hook)"
}

func (c *Codex) OpenDelivery(s *contract.LocalSession, sig contract.Signal) (contract.Delivery, error) {
	if s == nil || !ThreadRe.MatchString(s.Key) {
		return nil, contract.NewRefusal("invalid Codex session: expected thread identifier")
	}
	if err := prepareMailbox(mailboxOf(c.mailboxes, s.Key)); err != nil {
		return nil, contract.NewRefusal("cannot prepare Codex mailbox (%v)", err)
	}
	v, err := c.machine.Lock(filepath.Join(c.mailboxes, state.Safe(s.Key)+".deliver.lock"))
	if err != nil {
		return nil, contract.NewRefusal("delivery lock failed: %v", err)
	}
	if v == nil {
		return nil, contract.NewAlreadyDeliveredRefusal("another deliverer already holds this Codex session (deliverer lock)")
	}
	l := &codexDelivery{tool: c, key: s.Key, mailbox: mailboxOf(c.mailboxes, s.Key), lock: v,
		handed: map[string]bool{}, stop: make(chan struct{})}
	if s.WithSessionID {
		l.sid = s.SessionID
	}
	if sig.WithSessionID {
		l.sid = sig.SessionID
	}
	c.Daemon()
	go l.watchOver()
	return c.deliveries.Keep(s.Key, l), nil
}

// The client identifier of a message is `agora-<number>`; a connector notice, without a number, takes the hash of its text.
func clientIdent(text, id string) string {
	if id != "" {
		return "agora-" + state.Safe(id)
	}
	h := sha1.Sum([]byte(text))
	return fmt.Sprintf("agora-avis-%s-%d", hex.EncodeToString(h[:])[:12], time.Now().UnixMilli())
}

func (l *codexDelivery) Deliver(text string, msg *contract.DeliveryMessage) error {
	var id string
	if msg != nil {
		id = msg.ID
	}
	client := clientIdent(text, id)
	l.mu.Lock()
	if l.handed[client] {
		l.mu.Unlock()
		return nil
	}
	l.mu.Unlock()
	// Refused: the message stays with Odea, the session keeps waiting.
	if err := l.tool.checkGlobalMCP(); err != nil {
		return contract.NewRefusal("%v", err)
	}
	model, effort := l.tool.spawnModelEffort(l.key)
	lane, err := l.tool.Daemon().Deposit(l.key, client, text, model, effort)
	if errors.Is(err, ErrDaemonMissing) {
		if e := depositLetter(l.mailbox, client, text); e != nil {
			return contract.NewFailure("Codex daemon unreachable and fallback mailbox failed (%v)", e)
		}
		lane = "mailbox (end of turn)"
		err = nil
	}
	if err != nil {
		return contract.NewFailure("deposit to Codex daemon: %v", err)
	}
	l.mu.Lock()
	l.handed[client] = true
	l.lane = lane
	l.mu.Unlock()
	return nil
}

func (l *codexDelivery) watchOver() {
	t := time.NewTicker(watchPeriod)
	defer t.Stop()
	for {
		select {
		case <-l.stop:
			return
		case <-t.C:
		}
		d := l.tool.daemonIfStarted()
		if d == nil || !pending(l.mailbox) || l.heldByAudit() {
			continue
		}
		if ready, complete, _ := d.State(); !ready || !complete {
			continue
		}
		model, effort := l.tool.spawnModelEffort(l.key)
		for _, x := range collectLetters(l.mailbox) {
			if _, err := d.Deposit(l.key, x.ID, x.Text, model, effort); err != nil {
				_ = depositLetterForced(l.mailbox, x)
				break
			}
		}
	}
}

// While held, the failure is reported again on a held batch's backoff, so it reaches Odea's threshold; the journal logs each reason once.
// Lifting the hold reports nothing: only a turn that ran is a success.
func (l *codexDelivery) heldByAudit() bool {
	var reason string
	if err := l.tool.checkGlobalMCP(); err != nil {
		reason = err.Error()
	}
	now := l.tool.now()
	l.mu.Lock()
	newReason := reason != l.held
	l.held = reason
	if reason == "" {
		l.heldTimes, l.heldUntil = 0, time.Time{}
		l.mu.Unlock()
		return false
	}
	report := !now.Before(l.heldUntil)
	if report {
		l.heldTimes++
		l.heldUntil = now.Add(turnspine.RefusalWait(l.heldTimes))
	}
	l.mu.Unlock()
	if newReason {
		l.tool.say("conversation " + l.key + ": " + reason)
	}
	if report {
		l.tool.TurnFailed(l.key, false, reason)
	}
	return true
}

// The letter's id is still in read/: it is removed from there first.
func depositLetterForced(b string, x letter) error {
	_, r, _ := mailboxFolders(b)
	if x.ID != "" {
		m, _ := filepath.Glob(filepath.Join(r, "*-agora-"+x.ID+".json"))
		for _, f := range m {
			_ = os.Remove(f)
		}
	}
	return depositLetter(b, x.ID, x.Text)
}

func (l *codexDelivery) Pulse() (bool, string, bool) {
	if finishedOne(l.tool.mailboxes, l.key) {
		return false, "Codex session ended (SessionEnd hook)", false
	}
	if d := l.tool.daemonIfStarted(); d != nil {
		if st, _, ok := d.KnownStatus(l.key); ok && st.Type == NotLoadedStatus {
			return false, "Codex thread unloaded from daemon (session closed)", false
		}
	}
	return true, "", false
}

// A resume (SessionStart resume) erases a noted end.
func (l *codexDelivery) Refresh(sig contract.Signal) {
	if sig.WithSessionID {
		l.mu.Lock()
		l.sid = sig.SessionID
		l.mu.Unlock()
	}
}

func (l *codexDelivery) Detail() string {
	d := l.tool.daemonIfStarted()
	if d == nil {
		return "via Codex daemon (not connected yet)"
	}
	ready, complete, reason := d.State()
	if ready && complete {
		return "via Codex daemon: thread/queue/add when idle, turn/steer mid-turn"
	}
	return "at turn end only (Stop hook): " + contract.Truncate(reason, 120)
}

func (l *codexDelivery) SessionID() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sid
}

func (l *codexDelivery) Close() error {
	l.mu.Lock()
	if l.stoppedOne {
		l.mu.Unlock()
		return nil
	}
	l.stoppedOne = true
	close(l.stop)
	l.mu.Unlock()
	l.tool.deliveries.Forget(l.key, l)
	if l.lock != nil {
		return l.lock.Release()
	}
	return nil
}
