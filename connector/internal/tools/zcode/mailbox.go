package zcode

// The ZCode mailboxes: paths specific to the tool (`delivery` does not know ZCode —
// these paths live here, not as a package variable modifiable from outside).

import (
	"os"
	"path/filepath"

	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

// Raw value, `~` not expanded: `watch.go` compares it with the literal default in `restartCommand`.
func mailboxesRoot() string {
	if d := os.Getenv("ZCODE_MAILBOX_ROOT"); d != "" {
		return d
	}
	return Mailboxes
}

func ZCodeMailboxes() string { return machine.Expand(mailboxesRoot()) }

func ZCodeWatchLock(sess string) string {
	return filepath.Join(ZCodeMailboxes(), sess, ".attendre.lock")
}

// Shared with `delivery.StateDir` by convention only (~/.odea/etat).
func stateFolder() string { return machine.Expand(state.StateDir()) }

// ZCodeWatchFile: the watch command set at welcome (the prompt and end-of-turn
// hook shim re-read it; its absence: not on Odea).
func ZCodeWatchFile(sess string) string {
	return filepath.Join(stateFolder(), "zcode_"+state.Safe(sess)+".veille")
}

func ZCodeDelivererLock(sess string) string {
	return filepath.Join(stateFolder(), "zcode_"+state.Safe(sess)+".deliver.lock")
}
