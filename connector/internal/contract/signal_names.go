package contract

import "encoding/json"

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

// Keys of signals written before the English names, still read from older commands, services and state files.
var LegacySignalKeys = map[string]string{
	"outil": "tool", "cle": "key", "jeton": "token", "nom": "name", "depot": "repository",
	"acces": "access", "boite": "mailbox", "signe_le": "signalled_at", "veille_vivante": "live_watch",
}

// A key already present under its new name wins over the legacy one.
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

func AccessToWire(v string) string {
	if v == accessInCode {
		return accessOnWire
	}
	return v
}

func AccessFromWire(v string) string {
	if v == accessOnWire {
		return accessInCode
	}
	return v
}
