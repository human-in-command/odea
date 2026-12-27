package contract

import "encoding/json"

// Names of the signals of the local protocol (hook shim, watch and system
// commands → service of the machine).
const (
	SignalStart           = "start"
	SignalOff             = "off"
	SignalPermission      = "permission"
	SignalWait            = "wait"
	SignalStop            = "stop"
	SignalTurnsInFlight   = "turns_in_flight"
	SignalSuspendDelivery = "suspend_delivery"
	SignalLiftDelivery    = "lift_delivery"
	SignalTools           = "tools"
	SignalZCodeRepository = "zcode_repository"
	SignalGeminiShim      = "gemini_shim"
	SignalCursorShim      = "cursor_shim"
	SignalEndCheck        = "end_check"
	SignalRateLimits      = "rate_limits"
)

// Moments carried by the gemini_shim signal.
const (
	GeminiBeforeTool       = "before_tool"
	GeminiBeforeInvocation = "before_invocation"
	GeminiAfterInvocation  = "after_invocation"
)

// The one value of a signal that differs between the code and what is
// written (socket, state file).
const (
	accessInCode = "commande"
	accessOnWire = "command"
)

// LegacySignalKeys: the keys of a signal as written before they were English
// (older commands and services, older state files), and their names now.
var LegacySignalKeys = map[string]string{
	"outil": "tool", "cle": "key", "jeton": "token", "nom": "name", "depot": "repository",
	"acces": "access", "boite": "mailbox", "signe_le": "signalled_at", "veille_vivante": "live_watch",
}

// RenamedRaw returns a copy of m with its legacy keys renamed. A key already
// present under its new name wins over the legacy one.
func RenamedRaw(m map[string]json.RawMessage, names map[string]string) map[string]json.RawMessage {
	if m == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(m))
	for k, v := range m {
		if _, legacy := names[k]; !legacy {
			out[k] = v
		}
	}
	for old, name := range names {
		if v, ok := m[old]; ok {
			if _, present := out[name]; !present {
				out[name] = v
			}
		}
	}
	return out
}

// AccessToWire: the access of a session as written.
func AccessToWire(v string) string {
	if v == accessInCode {
		return accessOnWire
	}
	return v
}

// AccessFromWire: the access of a session as the code reads it.
func AccessFromWire(v string) string {
	if v == accessOnWire {
		return accessInCode
	}
	return v
}
