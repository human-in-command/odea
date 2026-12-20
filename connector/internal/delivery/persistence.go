// The state on the machine: the persistence of the served sessions (for
// resumption after a restart of the connector).
package delivery

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
)

// -- the state on the machine ----------------------------------------------

// stateLine: a validated signal, as a state line (Signal.View already carries
// the same omission of untransmitted fields; only the token has an extra
// rule, kept only if `garder`).
func stateLine(sig contract.Signal, keep bool) *pyjson.Object {
	v := sig.View()
	if !keep {
		delete(v, "token")
	}
	o := pyjson.New()
	for _, k := range SignalFields {
		if x, ok := v[k]; ok {
			o.Set(k, x)
		}
	}
	return o
}

// sessionStateLine returns the serialized session line with optional unconfirmed
// delivery receipts (omitted when toAck is empty or invalid).
func sessionStateLine(sig contract.Signal, keep bool, toAck string, acking map[string]bool) *pyjson.Object {
	o := stateLine(sig, keep)
	if _, _, ok := CursorMark(toAck); !ok {
		return o
	}
	o.Set("to_ack", toAck)
	if len(acking) > 0 {
		ids := make([]string, 0, len(acking))
		for id, ok := range acking {
			if ok && id != "" {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			sort.Strings(ids)
			o.Set("acking", ids)
		}
	}
	return o
}

// readPendingAcks parses and validates to_ack and acking from a persisted session
// entry. If to_ack is missing or invalid, any orphan acking entries are discarded.
func readPendingAcks(raw map[string]any) (string, map[string]bool) {
	toAck, ok := raw["to_ack"].(string)
	if !ok {
		return "", nil
	}
	toAck = strings.TrimSpace(toAck)
	if _, _, valid := CursorMark(toAck); !valid {
		return "", nil
	}
	var acking map[string]bool
	add := func(id string) {
		if id == "" {
			return
		}
		if acking == nil {
			acking = map[string]bool{}
		}
		acking[id] = true
	}
	switch xs := raw["acking"].(type) {
	case []any:
		for _, v := range xs {
			if s, ok := v.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, s := range xs {
			add(s)
		}
	}
	return toAck, acking
}

// restorePendingAcks restores any persisted pending receipts matching s.SessionID
// from l.toResume and consumes those entries. Caller must hold l.mu.
func (l *Deliverer) restorePendingAcks(s *Served) {
	var rest []map[string]any
	for _, raw := range l.toResume {
		if n, _ := pyjson.Int(raw["session_id"]); n == s.SessionID {
			toAck, acking := readPendingAcks(raw)
			if toAck != "" {
				s.toAck = Further(s.toAck, toAck)
				if len(acking) > 0 {
					if s.acking == nil {
						s.acking = map[string]bool{}
					}
					for id := range acking {
						s.acking[id] = true
					}
				}
			}
			continue
		}
		rest = append(rest, raw)
	}
	l.toResume = rest
}

// resumeLater keeps a session whose tool the owner has just excluded among
// those to resume: it is served again once the tool is allowed again.
func (l *Deliverer) resumeLater(s *Served) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s.closed {
		return
	}
	sig := s.Signal
	sig.SessionID, sig.WithSessionID = s.SessionID, true
	if sl, ok := s.Delivery.(contract.SignalledAt); ok {
		sig.SignalledAt, sig.WithSignalledAt = sl.SignalledAt(), true
	}
	// Through JSON, like a line read back from the state file.
	d := json.NewDecoder(strings.NewReader(pyjson.DumpsAscii(sessionStateLine(sig, true, s.toAck, s.acking))))
	d.UseNumber()
	var line map[string]any
	if d.Decode(&line) != nil {
		return
	}
	var rest []map[string]any
	for _, x := range l.toResume {
		if n, _ := pyjson.Int(x["session_id"]); n != s.SessionID {
			rest = append(rest, x)
		}
	}
	l.toResume = append(rest, line)
}

// Persist follows `persister`: the state (0600, atomic).
// Lock order: persistMu -> mu (never reversed); mu is released before WriteAtomic.
func (l *Deliverer) Persist() {
	if l.File == "" {
		return
	}
	l.persistMu.Lock()
	defer l.persistMu.Unlock()
	l.mu.Lock()
	lines := []any{}
	servedList := map[int64]bool{}
	for _, s := range l.list() {
		if s.closed {
			continue
		}
		sig := s.Signal
		sig.SessionID, sig.WithSessionID = s.SessionID, true
		if sl, ok := s.Delivery.(contract.SignalledAt); ok {
			sig.SignalledAt, sig.WithSignalledAt = sl.SignalledAt(), true
		}
		lines = append(lines, sessionStateLine(sig, l.KeepTokens, s.toAck, s.acking))
		servedList[s.SessionID] = true
	}
	for _, raw := range l.toResume {
		if n, _ := pyjson.Int(raw["session_id"]); !servedList[n] {
			if sig, err := ReadSignal(raw); err == nil {
				toAck, acking := readPendingAcks(raw)
				lines = append(lines, sessionStateLine(sig, l.KeepTokens, toAck, acking))
			}
		}
	}
	l.mu.Unlock()
	body := pyjson.DumpsAscii(pyjson.O("version", 1, "sessions", lines))
	if err := machine.WriteAtomic(l.File, []byte(body), 0o600); err != nil {
		l.journal(fmt.Sprintf("delivery state not written (%T)", err))
	}
}

// Resume follows `reprendre`: at startup, the sessions the connector was
// serving (their cursors are at Odea's).
func (l *Deliverer) Resume() []int64 {
	if l.File == "" {
		return nil
	}
	b, err := os.ReadFile(l.File)
	if err != nil {
		return nil
	}
	var raw map[string]any
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.UseNumber()
	if d.Decode(&raw) != nil {
		return nil
	}
	l.mu.Lock()
	if list, ok := raw["sessions"].([]any); ok {
		for _, x := range list {
			if m, ok := x.(map[string]any); ok {
				l.toResume = append(l.toResume, contract.Renamed(m, contract.LegacySignalKeys))
			}
		}
	}
	l.mu.Unlock()
	return l.ResumePending()
}

// ResumePending follows `reprendre_en_attente`.
func (l *Deliverer) ResumePending() []int64 {
	l.mu.Lock()
	todo := append([]map[string]any(nil), l.toResume...)
	l.mu.Unlock()
	var resumedList []int64
	for _, raw := range todo {
		if l.toolState(pyjson.Str(raw["tool"])) == "excluded" {
			continue // the owner may allow the tool again
		}
		sig, err := ReadSignal(raw)
		if err == nil {
			_, err = l.serve(sig, 0, false, true)
		}
		if err == nil {
			resumedList = append(resumedList, sig.SessionID)
		} else {
			var rl *DeliveryRefusal
			code, why := "erreur_connecteur", fmt.Sprintf("%T", err)
			if errors.As(err, &rl) {
				code, why = rl.Code, rl.Why
			}
			if code == "agora_injoignable" || strings.HasPrefix(code, "http_5") {
				continue // Odea comes back: at the next try
			}
			// a dead but wakeable Claude session (the connector knows its
			// conversation: it will restart it) is not abandoned — its line
			// remains, resumed at the next try.
			if code == "session_introuvable" {
				if o := l.Tools[pyjson.Str(raw["tool"])]; o != nil {
					if rc, ok := o.(contract.ConnectorWakeup); ok && rc.WokenByConnector(pyjson.Str(raw["key"])) {
						continue
					}
				}
			}
			l.journal(fmt.Sprintf("session %s not resumed: %s (%s)", pyjson.Str(raw["session_id"]), code, why))
		}
		l.mu.Lock()
		var rest []map[string]any
		for _, x := range l.toResume {
			if !reflect.DeepEqual(x, raw) {
				rest = append(rest, x)
			}
		}
		l.toResume = rest
		l.mu.Unlock()
	}
	l.mu.Lock()
	l.resumedAt = l.Clock()
	l.mu.Unlock()
	l.Persist()
	return resumedList
}
