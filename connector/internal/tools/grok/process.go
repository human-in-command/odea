package grok

import (
	"odea/connector/internal/tools/turnspine"
)

// The spine's own turn process, never a wrapper: its Fingerprint (pid, output files) is what the
// persisted state saves, so a restarted connector finds the turn.
type currentTurn = turnspine.Turn
