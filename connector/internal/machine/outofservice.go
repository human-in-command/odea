package machine

// Spawn a process outside odea.service's control group (KillMode=control-group).
// On Linux with user systemd, systemd-run places it in a transient scope under
// odea-sessions.slice (with ManagedOOMMemoryPressure=kill when supported) so
// systemd-oomd kills only the offending scope. Elsewhere: command as is.

import (
	"strings"
)

// SessionSlice is the dedicated systemd user slice for spawned session scopes.
const SessionSlice = "odea-sessions.slice"

// OutOfServiceCommand (pure): `cmd` wrapped in a transient scope in SessionSlice.
func OutOfServiceCommand(systemdRun string, cmd []string, unit string) []string {
	return outOfServiceCommand(systemdRun, cmd, unit, false)
}

func outOfServiceCommand(systemdRun string, cmd []string, unit string, oomPressureKill bool) []string {
	name := UnitName(unit)
	out := []string{systemdRun, "--user", "--scope", "--collect", "--quiet", "--slice=" + SessionSlice}
	if oomPressureKill {
		out = append(out, "-p", "ManagedOOMMemoryPressure=kill")
	}
	out = append(out, "--unit="+name, "--description="+name, "--")
	return append(out, cmd...)
}

// UnitName: a valid systemd unit name (letters, digits, `:_.-`, the rest as
// `-`), 200 characters at most.
func UnitName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == ':', r == '_', r == '.', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	n := b.String()
	if len(n) > 200 {
		n = n[:200]
	}
	if n == "" {
		n = "odea"
	}
	return n
}
