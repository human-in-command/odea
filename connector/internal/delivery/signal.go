// The signal of a hook shim (`Signal`): reading it from raw JSON.
package delivery

import (
	"encoding/json"

	"odea/connector/internal/contract"
)

// -- the signals -----------------------------------------------------------

func normalizeSignalAccess(access string) string {
	access = contract.AccessFromWire(access)
	if access != "" && access != "api" && access != "commande" {
		return "api"
	}
	return access
}

func validateTypedSignal(sig contract.Signal) (contract.Signal, error) {
	if sig.Tool == "" {
		return contract.Signal{}, refusal("signal_illisible", "missing tool")
	}
	if !sig.WithSessionID || sig.SessionID <= 0 {
		return contract.Signal{}, refusal("signal_illisible", "missing session_id (Odea number)")
	}
	if !reKey.MatchString(sig.Key) {
		return contract.Signal{}, refusal("signal_illisible", "missing or unreadable tool session key")
	}
	if sig.WithPID && sig.PID <= 1 {
		return contract.Signal{}, refusal("signal_illisible", "unreadable pid")
	}
	s := contract.Signal{
		Tool:          sig.Tool,
		SessionID:     sig.SessionID,
		WithSessionID: true,
		Key:           sig.Key,
		Socket:        sig.Socket,
		Token:         sig.Token,
		Mode:          sig.Mode,
		Name:          sig.Name,
		Repository:    sig.Repository,
		Cwd:           sig.Cwd,
		Access:        normalizeSignalAccess(sig.Access),
	}
	if sig.WithPID {
		s.PID, s.WithPID = sig.PID, true
	}
	if sig.WithInbox {
		s.Inbox, s.WithInbox = sig.Inbox, true
	}
	if sig.WithSignalledAt {
		s.SignalledAt, s.WithSignalledAt = sig.SignalledAt, true
	}
	if sig.Action > 0 {
		s.Action = sig.Action
	}
	return s, nil
}

// ReadSignal follows `lire_signal`: the signal of a hook shim (or taken back
// from the state, or already built by `accueil.Deliver`), validated.
func ReadSignal(raw any) (contract.Signal, error) {
	if sig, ok := raw.(contract.Signal); ok {
		return validateTypedSignal(sig)
	}
	var zero contract.Signal
	obj, ok := rawObjectMap(raw)
	if !ok {
		return zero, refusal("signal_illisible", "JSON object expected")
	}
	m := renameRawKeys(obj, contract.LegacySignalKeys)
	tool, ok := jsonStringStrict(m["tool"])
	if !ok || tool == "" {
		return zero, refusal("signal_illisible", "missing tool")
	}
	sid, ok := jsonInt(m["session_id"])
	if !ok || sid <= 0 {
		return zero, refusal("signal_illisible", "missing session_id (Odea number)")
	}
	key, ok := jsonStringStrict(m["key"])
	if !ok || !reKey.MatchString(key) {
		return zero, refusal("signal_illisible", "missing or unreadable tool session key")
	}
	s := contract.Signal{Tool: tool, SessionID: sid, WithSessionID: true, Key: key}
	if v, present := m["pid"]; present && !isJSONNullOrEmpty(v) {
		p, ok := jsonIntValue(v)
		if !ok || p <= 1 {
			return zero, refusal("signal_illisible", "unreadable pid")
		}
		s.PID, s.WithPID = p, true
	}
	texts := map[string]*string{"socket": &s.Socket, "token": &s.Token, "mode": &s.Mode,
		"name": &s.Name, "repository": &s.Repository, "cwd": &s.Cwd, "access": &s.Access}
	for _, k := range []string{"socket", "token", "mode", "name", "repository", "cwd", "access"} {
		if v, present := m[k]; present && !isJSONNullOrEmpty(v) {
			sv, ok := jsonStringStrict(v)
			if !ok {
				return zero, refusal("signal_illisible", k+": string expected")
			}
			*texts[k] = sv
		}
	}
	s.Access = normalizeSignalAccess(s.Access)
	if v, present := m["mailbox"]; present && !isJSONNullOrEmpty(v) {
		if b, ok := jsonBoolStrict(v); ok {
			s.Inbox, s.WithInbox = b, true
		}
	}
	if v, present := m["signalled_at"]; present && !isJSONNullOrEmpty(v) {
		if f, ok := jsonFloat(v); ok {
			s.SignalledAt, s.WithSignalledAt = f, true
		}
	}
	s.Action = actionOfRaw(m["action"])
	return s, nil
}

// actionOfRaw: the spawn action number of a signal; 0 if it is absent or
// unreadable — never a refusal: Odea then attaches by key, as before.
func actionOfRaw(v json.RawMessage) int64 {
	if n, ok := jsonInt(v); ok && n > 0 {
		return n
	}
	return 0
}

func pidOf(s contract.Signal) (int, bool) { return s.PID, s.WithPID && s.PID > 0 }
