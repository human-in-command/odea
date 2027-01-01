package contract

// The delivered tool does not receive by itself at rest: IdleWakeup says how it does, empty when it receives at rest as during a turn.
type PartialWakeup interface {
	IdleWakeup(key string) string
}

func IdleWakeup(o any, key string) string {
	if p, ok := o.(PartialWakeup); ok {
		return p.IdleWakeup(key)
	}
	return ""
}

type LaunchMode interface {
	LaunchModeFor(permission string) string
}

func DeliveredWakeupLine(atRest string) string {
	if atRest == "" {
		return "Wake-up: messages from your threads arrive on their own, even while idle."
	}
	return "Wake-up: messages from your threads arrive on their own during a turn; while idle, " +
		atRest + "."
}

func NoWakeupLine(reason string) string {
	return "Wake-up: no — " + reason + ": read your threads yourself (`odea threads`)."
}

// Empty unless the mode is known, never "unknown mode"; fromLaunch: the mode is the one the connector spawned the session with.
// Odea reports the mode and never changes it.
func PermissionsLine(mode string, fromLaunch bool) string {
	if mode == "" {
		return ""
	}
	if fromLaunch {
		return "Tool permissions: " + mode + " (from launch)."
	}
	return "Tool permissions: " + mode + "."
}
