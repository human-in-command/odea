package zcode

// The turn state and activity of a ZCode session, read from the local database. A
// `turn_usage` line is only written at the end of a turn (never `running`): the
// turn in progress is read from the last message of the session — from the user, or
// from the assistant not finished yet or waiting for the result of its tools.

import (
	"time"

	"odea/connector/internal/contract"
)

// turnFrozenAfter: a turn without writes for longer than this is no longer asserted —
// the process may have died in the middle of a turn.
const turnFrozenAfter = 20 * time.Minute

// Last: what the database says about the end of a session. Instants are in
// milliseconds, 0 unknown.
type Last struct {
	WithMessage       bool
	Role, Finish      string
	Created, Modified int64
	Terminated        int64
	TurnStart         int64
	LastTurnEnd       int64
}

// ActivityOf (pure): the activity of the session and whether it is in a turn.
// `connu` false: nothing to say (no message, or a frozen turn).
func ActivityOf(d Last, now time.Time) (a contract.Activity, inTurn, known bool) {
	if !d.WithMessage {
		return contract.Activity{}, false, false
	}
	inTurn = d.Role == "user" || (d.Role == "assistant" && (d.Terminated == 0 || d.Finish == "tool-calls"))
	if d.LastTurnEnd > 0 && d.LastTurnEnd >= d.Created {
		inTurn = false
	}
	if !inTurn {
		a = contract.Activity{State: contract.ActivityIdle}
		end := d.LastTurnEnd
		if end == 0 {
			end = maxI(d.Terminated, d.Modified)
		}
		if end > 0 {
			a.Since = ISODate(intToInstant(end))
		}
		return a, false, true
	}
	seen := maxI(maxI(d.Modified, d.Terminated), d.Created)
	if seen > 0 && now.Sub(intToInstant(seen)) > turnFrozenAfter {
		return contract.Activity{}, false, false
	}
	a = contract.Activity{State: contract.ActivityWorking, Detail: "tour"}
	if d.Role == "assistant" && d.Terminated > 0 {
		a.Detail = "outil"
	}
	start := d.TurnStart
	if start == 0 || start > d.Created {
		start = d.Created
	}
	if start > 0 {
		a.Since = ISODate(intToInstant(start))
	}
	return a, true, true
}

func maxI(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func (z *ZCode) ReadActivity(s *contract.LocalSession) (contract.Activity, bool, error) {
	m, _ := z.metric(s)
	return m.Activity, m.WithActivity, nil
}
func (z *ZCode) ReadActivityCondition(*contract.LocalSession) string { return z.baseCondition() }

// ReadTokens: contract.ReadsTokens — the sum of the session's `model_usage`
// (subagents have their own sessions: they are not in it).
func (z *ZCode) ReadTokens(s *contract.LocalSession) (*contract.Tokens, error) {
	m, _ := z.metric(s)
	return m.Tokens, nil
}
func (z *ZCode) ReadTokensCondition(*contract.LocalSession) string { return z.baseCondition() }
