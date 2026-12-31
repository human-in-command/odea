package delivery

import "odea/connector/internal/contract"

// saidMode: the permission mode told to the welcome of a session, kept for
// `agora fiche` (lost at the restart of the connector: the line stays
// silent).
type saidMode struct {
	mode       string
	fromLaunch bool
}

// The mode the session's hook saw (permission_mode, else the ancestors' command line); for a session born from a connector action, the spawn's configured mode (fromLaunch).
// "" otherwise: never a guessed mode.
func (a *Welcome) SessionModeOf(sig contract.Signal) (mode string, fromLaunch bool) {
	if sig.Mode != "" {
		return sig.Mode, false
	}
	ml, ok := a.tool(sig.Tool).(contract.LaunchMode)
	if sig.Action > 0 && ok && a.LaunchPermission != nil {
		if m := ml.LaunchModeFor(a.LaunchPermission(sig.Tool)); m != "" {
			return m, true
		}
	}
	return "", false
}

func (a *Welcome) WakeupLines(sig contract.Signal, sid int64, wasDelivered bool, reason string) []string {
	mode, launched := a.SessionModeOf(sig)
	a.mu.Lock()
	if a.modes == nil {
		a.modes = map[int64]saidMode{}
	}
	a.modes[sid] = saidMode{mode, launched}
	a.mu.Unlock()
	return a.wakeupLines(sig.Tool, sig.Key, wasDelivered, reason, saidMode{mode, launched})
}

func (a *Welcome) wakeupLines(tool, key string, wasDelivered bool, reason string, m saidMode) []string {
	l := contract.NoWakeupLine(reason)
	if wasDelivered {
		l = contract.DeliveredWakeupLine(contract.IdleWakeup(a.tool(tool), key))
	}
	if p := contract.PermissionsLine(m.mode, m.fromLaunch); p != "" {
		return []string{l, p}
	}
	return []string{l}
}

func (a *Welcome) WakeupOf(sid int64) []string {
	a.mu.Lock()
	m := a.modes[sid]
	a.mu.Unlock()
	if a.Deliverer == nil {
		return a.wakeupLines("", "", false, CutDeliveryReason, m)
	}
	s := a.Deliverer.ServedOf(sid)
	if s == nil {
		return a.wakeupLines("", "", false, "the connector on this machine does not deliver this session", m)
	}
	return a.wakeupLines(s.Tool, s.Key, true, "", m)
}

const CutDeliveryReason = "delivery disabled on this machine (\"livraison\": false in the connector configuration)"
