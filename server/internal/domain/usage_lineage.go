package domain

import (
	"sort"
	"time"

	"odea/shared/apiv3"
)

// UsageLineageEdge is one completed handoff from a session to its successor.
type UsageLineageEdge struct {
	PredecessorID int64
	SuccessorID   int64
	Trigger       HandoffTrigger
	RequestedAt   time.Time
	DoneAt        time.Time
}

// UsageLineageSession is a session of a chain as the steps show it.
type UsageLineageSession struct {
	ID           int64
	Code         string
	Role         string
	Tool         string
	Model        *string
	BillingTier  apiv3.BillingTier
	AccountLabel string
	StartedAt    time.Time
	EndedAt      *time.Time
}

// BuildUsageLineage returns the handoff chain of sessionID from the oldest
// session to the newest, or nil when the session never handed over nor took
// over (a chain of one is not a history). Each step carries the cause and
// duration of the handoff that left it for the next step; the last step has
// none. When a session handed over more than once, the earliest completed
// handoff leads the chain, so the chain stays a line.
//
// When visible is not nil, the steps it rejects are dropped with no trace. A
// kept step followed by a dropped one loses its handoff cause and duration, and
// a chain left with fewer than two steps is nil.
func BuildUsageLineage(sessionID int64, edges []UsageLineageEdge, sessions []UsageLineageSession, visible func(sessionID int64) bool) []apiv3.UsageLineageStep {
	next := make(map[int64]UsageLineageEdge)
	prev := make(map[int64]int64)
	sorted := append([]UsageLineageEdge(nil), edges...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].DoneAt.Before(sorted[j].DoneAt) })
	for _, e := range sorted {
		if _, taken := next[e.PredecessorID]; !taken {
			next[e.PredecessorID] = e
		}
		if _, taken := prev[e.SuccessorID]; !taken {
			prev[e.SuccessorID] = e.PredecessorID
		}
	}
	root, seen := sessionID, map[int64]bool{sessionID: true}
	for {
		p, ok := prev[root]
		if !ok || seen[p] {
			break
		}
		seen[p], root = true, p
	}
	byID := make(map[int64]UsageLineageSession, len(sessions))
	for _, s := range sessions {
		byID[s.ID] = s
	}
	var steps []apiv3.UsageLineageStep
	visited := map[int64]bool{}
	for id, ok := root, true; ok && !visited[id]; {
		visited[id] = true
		s, known := byID[id]
		if !known {
			break
		}
		step := lineageStep(s)
		e, hasNext := next[id]
		if hasNext {
			if _, nextKnown := byID[e.SuccessorID]; nextKnown {
				cause := handoffEdgeCause(e.Trigger)
				dur := int64(e.DoneAt.Sub(e.RequestedAt).Seconds())
				if dur < 0 {
					dur = 0
				}
				step.HandoffCause, step.HandoffDurationS = &cause, &dur
			}
		}
		steps = append(steps, step)
		id, ok = e.SuccessorID, hasNext
	}
	if visible != nil {
		steps = filterLineageSteps(steps, visible)
	}
	if len(steps) < 2 {
		return nil
	}
	return steps
}

// filterLineageSteps keeps the visible steps. A step whose successor in the full
// chain was dropped gives up its handoff cause and duration: they describe a
// link to a step the filter hides.
func filterLineageSteps(steps []apiv3.UsageLineageStep, visible func(int64) bool) []apiv3.UsageLineageStep {
	kept := make([]apiv3.UsageLineageStep, 0, len(steps))
	for i, st := range steps {
		if !visible(st.SessionID) {
			continue
		}
		if i+1 < len(steps) && !visible(steps[i+1].SessionID) {
			st.HandoffCause, st.HandoffDurationS = nil, nil
		}
		kept = append(kept, st)
	}
	return kept
}

func handoffEdgeCause(t HandoffTrigger) apiv3.UsageHandoffCause {
	if t == HandoffTriggerAuto {
		return apiv3.UsageHandoffCauseContext
	}
	return apiv3.UsageHandoffCauseManual
}

func lineageStep(s UsageLineageSession) apiv3.UsageLineageStep {
	step := apiv3.UsageLineageStep{
		SessionID: s.ID, Tool: s.Tool, Model: s.Model,
		StartedAt: s.StartedAt.UTC().Format(time.RFC3339Nano),
	}
	if s.Code != "" {
		c := s.Code
		step.Code = &c
	}
	if s.Role != "" {
		r := s.Role
		step.Role = &r
	}
	if s.BillingTier != "" {
		t := s.BillingTier
		step.BillingTier = &t
	}
	if s.AccountLabel != "" {
		l := s.AccountLabel
		step.AccountLabel = &l
	}
	if s.EndedAt != nil {
		e := s.EndedAt.UTC().Format(time.RFC3339Nano)
		step.EndedAt = &e
	}
	return step
}
