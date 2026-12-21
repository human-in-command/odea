// The state on the machine: the persistence of the served sessions (for
// resumption after a restart of the connector).
package delivery

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

type persistedSession struct {
	Tool        string   `json:"tool,omitempty"`
	SessionID   *int64   `json:"session_id,omitempty"`
	Key         string   `json:"key,omitempty"`
	PID         *int     `json:"pid,omitempty"`
	Socket      string   `json:"socket,omitempty"`
	Token       string   `json:"token,omitempty"`
	Mode        string   `json:"mode,omitempty"`
	Name        string   `json:"name,omitempty"`
	Repository  string   `json:"repository,omitempty"`
	Cwd         string   `json:"cwd,omitempty"`
	Access      string   `json:"access,omitempty"`
	Mailbox     *bool    `json:"mailbox,omitempty"`
	SignalledAt *float64 `json:"signalled_at,omitempty"`
	Action      *int64   `json:"action,omitempty"`
	ToAck       string   `json:"to_ack,omitempty"`
	Acking      []string `json:"acking,omitempty"`
}

type persistedState struct {
	Version  int                `json:"version"`
	Sessions []persistedSession `json:"sessions"`
}

type persistedEntry struct {
	Tool          string
	SessionID     int64
	SessionIDText string
	Key           string
	ToAck         string
	Acking        map[string]bool
	Raw           json.RawMessage
}

// -- the state on the machine ----------------------------------------------

// stateLine: a validated signal, as a state line (omitting untransmitted fields
// and dropping token unless keep is true).
func stateLine(sig contract.Signal, keep bool) persistedSession {
	out := persistedSession{
		Tool:       sig.Tool,
		Key:        sig.Key,
		Socket:     sig.Socket,
		Mode:       sig.Mode,
		Name:       sig.Name,
		Repository: sig.Repository,
		Cwd:        sig.Cwd,
		Access:     contract.AccessToWire(sig.Access),
	}
	if keep {
		out.Token = sig.Token
	}
	if sig.WithSessionID {
		sid := sig.SessionID
		out.SessionID = &sid
	}
	if sig.WithPID {
		pid := sig.PID
		out.PID = &pid
	}
	if sig.WithInbox {
		mb := sig.Inbox
		out.Mailbox = &mb
	}
	if sig.WithSignalledAt {
		sa := sig.SignalledAt
		out.SignalledAt = &sa
	}
	if sig.Action > 0 {
		act := sig.Action
		out.Action = &act
	}
	return out
}

// sessionStateLine returns the serialized session line with optional unconfirmed
// delivery receipts (omitted when toAck is empty or invalid).
func sessionStateLine(sig contract.Signal, keep bool, toAck string, acking map[string]bool) persistedSession {
	out := stateLine(sig, keep)
	if _, _, ok := CursorMark(toAck); !ok {
		return out
	}
	out.ToAck = toAck
	if len(acking) > 0 {
		ids := make([]string, 0, len(acking))
		for id, ok := range acking {
			if ok && id != "" {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			sort.Strings(ids)
			out.Acking = ids
		}
	}
	return out
}

// readPendingAcksRaw parses and validates to_ack and acking from a persisted
// session entry. If to_ack is missing or invalid, any orphan acking entries
// are discarded.
func readPendingAcksRaw(raw map[string]json.RawMessage) (string, map[string]bool) {
	toAck, ok := jsonStringStrict(raw["to_ack"])
	if !ok {
		return "", nil
	}
	toAck = strings.TrimSpace(toAck)
	if _, _, valid := CursorMark(toAck); !valid {
		return "", nil
	}
	var rawIDs []json.RawMessage
	if isJSONNullOrEmpty(raw["acking"]) || json.Unmarshal(raw["acking"], &rawIDs) != nil {
		return toAck, nil
	}
	var acking map[string]bool
	for _, elem := range rawIDs {
		id, ok := jsonStringStrict(elem)
		if !ok || id == "" {
			continue
		}
		if acking == nil {
			acking = map[string]bool{}
		}
		acking[id] = true
	}
	return toAck, acking
}

func entryFromRawObject(m map[string]json.RawMessage) persistedEntry {
	renamed := renameRawKeys(m, contract.LegacySignalKeys)
	rawBytes, _ := encodeJSON(renamed)
	sid, _ := jsonInt(renamed["session_id"])
	toAck, acking := readPendingAcksRaw(renamed)
	return persistedEntry{
		Tool:          jsonPyStrOr(renamed["tool"], ""),
		SessionID:     sid,
		SessionIDText: jsonPyStr(renamed["session_id"]),
		Key:           jsonPyStrOr(renamed["key"], ""),
		ToAck:         toAck,
		Acking:        acking,
		Raw:           rawBytes,
	}
}

// restorePendingAcks restores any persisted pending receipts matching s.SessionID
// from l.toResume and consumes those entries. Caller must hold l.mu.
func (l *Deliverer) restorePendingAcks(s *Served) {
	var rest []persistedEntry
	for _, entry := range l.toResume {
		if entry.SessionID == s.SessionID {
			if entry.ToAck != "" {
				s.toAck = Further(s.toAck, entry.ToAck)
				if len(entry.Acking) > 0 {
					if s.acking == nil {
						s.acking = map[string]bool{}
					}
					for id := range entry.Acking {
						s.acking[id] = true
					}
				}
			}
			continue
		}
		rest = append(rest, entry)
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
	raw, err := encodeJSON(sessionStateLine(sig, true, s.toAck, s.acking))
	if err != nil {
		return
	}
	m, ok := rawObjectMap(raw)
	if !ok {
		return
	}
	entry := entryFromRawObject(m)
	var rest []persistedEntry
	for _, x := range l.toResume {
		if x.SessionID != s.SessionID {
			rest = append(rest, x)
		}
	}
	l.toResume = append(rest, entry)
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
	lines := []persistedSession{}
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
	for _, entry := range l.toResume {
		if !servedList[entry.SessionID] {
			if sig, err := ReadSignal(entry.Raw); err == nil {
				lines = append(lines, sessionStateLine(sig, l.KeepTokens, entry.ToAck, entry.Acking))
			}
		}
	}
	l.mu.Unlock()
	body, err := encodeJSON(persistedState{Version: 1, Sessions: lines})
	if err != nil {
		l.journal(fmt.Sprintf("delivery state not written (%T)", err))
		return
	}
	if err := machine.WriteAtomic(l.File, body, 0o600); err != nil {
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
	var raw struct {
		Sessions []json.RawMessage `json:"sessions"`
	}
	if state.Unmarshal(b, &raw) != nil {
		return nil
	}
	l.mu.Lock()
	for _, item := range raw.Sessions {
		if m, ok := rawObjectMap(item); ok {
			l.toResume = append(l.toResume, entryFromRawObject(m))
		}
	}
	l.mu.Unlock()
	return l.ResumePending()
}

// ResumePending follows `reprendre_en_attente`.
func (l *Deliverer) ResumePending() []int64 {
	l.mu.Lock()
	todo := append([]persistedEntry(nil), l.toResume...)
	l.mu.Unlock()
	var resumedList []int64
	for _, entry := range todo {
		if l.toolState(entry.Tool) == "excluded" {
			continue // the owner may allow the tool again
		}
		sig, err := ReadSignal(entry.Raw)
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
				if o := l.Tools[entry.Tool]; o != nil {
					if rc, ok := o.(contract.ConnectorWakeup); ok && rc.WokenByConnector(entry.Key) {
						continue
					}
				}
			}
			l.journal(fmt.Sprintf("session %s not resumed: %s (%s)", entry.SessionIDText, code, why))
		}
		l.mu.Lock()
		var rest []persistedEntry
		for _, x := range l.toResume {
			if !bytes.Equal(x.Raw, entry.Raw) {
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
