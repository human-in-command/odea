// Dropping off the hook shim's messages on a thread.
package delivery

import (
	"encoding/json"
	"errors"
	"fmt"

	"odea/connector/internal/contract"
	"odea/connector/internal/incidents"
)

// -- drop off --------------------------------------------------------------

func (l *Deliverer) say(s *Served, text string) {
	release, free := l.use(s.Tool)
	if !free {
		return
	}
	defer release()
	if err := s.Delivery.Deliver(Prefix+" "+text, nil); err != nil {
		l.journal(fmt.Sprintf("failed to notify session %d (%s)", s.SessionID, err))
	}
}

type normalizedItem struct {
	msg Message
	err error
}

// Deposit follows `_deposer`: the elements of a page, in order.
func (l *Deliverer) Deposit(s *Served, items []json.RawMessage) {
	normalized := make([]normalizedItem, len(items))
	for i, it := range items {
		msg, err := Normalize(it)
		normalized[i] = normalizedItem{msg: msg, err: err}
	}
	l.depositNormalized(s, normalized)
}

func (l *Deliverer) depositNormalized(s *Served, items []normalizedItem) {
	release, free := l.use(s.Tool)
	if !free {
		return
	}
	defer release()
	_, ack, footer := contract.Properties(l.Tools[s.Tool])
	goos := ""
	if l.Machine != nil {
		goos = l.Machine.Name()
	}
	powershell := UnderPowerShell(goos, s.Signal.Shell)
	access := s.Signal.Access
	if access == "" {
		access = "api"
	}
	delivered, skipped, refused, ackedChanged := false, false, false, false
	for _, it := range items {
		if s.closed {
			break
		}
		if it.err != nil {
			l.journal(fmt.Sprintf("unreadable item for session %d: ignored", s.SessionID))
			continue
		}
		if l.pendingAck(s, it.msg.ID) {
			// Already written, its acknowledgement not yet confirmed: Odea
			// serves it again until then. Writing it again would show the
			// session the same message twice (agora#23).
			skipped = true
			continue
		}
		if !l.deliverOne(s, it.msg, ack, footer, access, powershell) {
			refused = true
			break
		}
		delivered = true
		if l.recordDepositedCursor(s, it.msg, ack) {
			ackedChanged = true
		}
		l.journal(fmt.Sprintf("deposited %s (thread %s) session %d", it.msg.ID, it.msg.Thread, s.SessionID))
		l.restored(s)
	}
	if skipped && !delivered && !refused {
		// Nothing new: only messages awaiting their acknowledgement. The
		// session waits for the next reading of the entries instead of a long
		// poll Odea would answer at once with the same page.
		s.nextTry = l.Clock() + EntriesS
	}
	if ackedChanged {
		l.Persist()
	}
	if delivered {
		l.reportActivity(false)
	}
}

func (l *Deliverer) deliverOne(s *Served, msg Message, ack, footer bool, access string, powershell bool) bool {
	thread := msg.Thread
	text := FormatFor(msg, !s.seenThreads[thread], footer, access, powershell)
	// awaited BEFORE the drop-off — a reading of the inputs that passed
	// between the drop-off and this line would lose the acknowledgement
	// (Claude Code returns a direct delivery right away).
	if ack {
		l.mu.Lock()
		s.entries[msg.ID] = msg.Cursor
		s.noteDeposited(msg.ID, deposited{thread: thread, le: l.Clock(), message: msg.Kind == "message" && !msg.System})
		l.mu.Unlock()
	}
	if err := s.Delivery.Deliver(text, &contract.DeliveryMessage{ID: msg.ID, Thread: thread}); err != nil {
		if ack {
			l.mu.Lock()
			delete(s.entries, msg.ID)
			delete(s.depositedList, msg.ID)
			l.mu.Unlock()
		}
		if errors.Is(err, contract.SessionEndedRefusal) {
			l.ended(s, err.Error())
		} else {
			l.failure(s, err.Error())
		}
		return false
	}
	if thread != "" {
		s.seenThreads[thread] = true
	}
	return true
}

func (l *Deliverer) recordDepositedCursor(s *Served, msg Message, ack bool) bool {
	ackedChanged := false
	l.mu.Lock()
	defer l.mu.Unlock()
	if !ack && msg.Cursor != "" {
		if next := Further(s.toAck, msg.Cursor); next != "" {
			if next != s.toAck {
				s.toAck = next
				ackedChanged = true
			}
			if msg.ID != "" {
				if s.acking == nil {
					s.acking = map[string]bool{}
				}
				if !s.acking[msg.ID] {
					s.acking[msg.ID] = true
					ackedChanged = true
				}
			}
		}
	}
	s.After = msg.Cursor
	return ackedChanged
}

// pendingAck: the message `id` was already written to the session and the
// page in hand may predate its acknowledgement — dropped off and not read
// (entries), read and not acknowledged (acking), or acknowledged after the
// poll that brought this page left (acked, agora#23: Odea answered that poll
// before the receipt existed).
func (l *Deliverer) pendingAck(s *Served, id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := s.entries[id]; ok {
		return true
	}
	if s.acking[id] {
		return true
	}
	seq, ok := s.acked[id]
	return ok && seq > s.pollSeq
}

type depositFailureDetails struct {
	SessionID int64 `json:"session_id"`
}

func (l *Deliverer) failure(s *Served, detail string) {
	now := l.Clock()
	firstFailure := !s.failingNow
	if firstFailure {
		s.failingNow, s.failingSince = true, now
		incidents.Report(incidents.Incident{
			Kind:        incidents.KindWakeFailure,
			Severity:    incidents.SeverityWarning,
			SessionCode: s.Key,
			Agent:       s.Signal.Name,
			Tool:        s.Tool,
			Message:     fmt.Sprintf("deposit refused for session %d: %s", s.SessionID, detail),
			Details: incidents.MarshalDetails(depositFailureDetails{
				SessionID: s.SessionID,
			}),
		})
	}
	l.journal(fmt.Sprintf("deposit refused for session %d: %s; retrying in %.0f s", s.SessionID, detail, s.backoff))
	s.nextTry = now + s.backoff
	s.backoff = min(s.backoff*2, MaxBackoffS)
}

// ended: the deposit crossed the end of the session (agora#23) — no
// wake_failure incident, no failing state: the message stays to deliver, and
// the polling (Pulse) detaches the session. A short retry covers a session
// that comes back (resume) before the polling sees it.
func (l *Deliverer) ended(s *Served, detail string) {
	l.journal(fmt.Sprintf("deposit for session %d not made: %s", s.SessionID, detail))
	s.nextTry = l.Clock() + s.backoff
}

func (l *Deliverer) restored(s *Served) {
	if !s.failingNow {
		return
	}
	duration := int64(l.Clock() - s.failingSince)
	s.failingNow, s.failingSince, s.backoff, s.nextTry = false, 0, 1, 0
	// Like the relay: a refused drop-off cannot be said in the session when
	// it happens; it is said when the drop-off passes again.
	l.say(s, fmt.Sprintf("restored (socket) after %d s.", duration))
}
