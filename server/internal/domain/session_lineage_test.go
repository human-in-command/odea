package domain_test

import (
	"testing"

	"odea/server/internal/domain"
)

func TestJoinsPredecessorLineage(t *testing.T) {
	handoff := domain.LineageContinuation{Cause: domain.LineageCauseHandoff, PredecessorIsCurrent: true}
	resumed := domain.LineageContinuation{Cause: domain.LineageCauseResumption, PredecessorIsCurrent: true}
	alone := domain.LineageContinuation{Cause: domain.LineageCauseNone, PredecessorIsCurrent: true}
	for name, tc := range map[string]struct {
		next domain.LineageContinuation
		want bool
	}{
		"completed handoff, same tool, other tool or wake-up": {handoff, true},
		"handoff after the predecessor was resumed by hand":   {domain.LineageContinuation{Cause: domain.LineageCauseHandoff}, true},
		"successor resumed from its own predecessor":          {domain.LineageContinuation{Cause: domain.LineageCauseHandoff, AlreadyShared: true, SuccessorHasOtherRelays: true}, true},
		"second successor of one session":                     {domain.LineageContinuation{Cause: domain.LineageCauseHandoff, PredecessorHandedOver: true}, false},
		"successor already continuing another lineage":        {domain.LineageContinuation{Cause: domain.LineageCauseHandoff, SuccessorHasOtherRelays: true}, false},
		"resumed conversation of the current relay":           {resumed, true},
		"resumed after a successor took over":                 {domain.LineageContinuation{Cause: domain.LineageCauseResumption}, false},
		"protected session declared again without proof":      {alone, false},
		"successor after its handoff was abandoned":           {alone, false},
		"session launched by hand to replace another":         {alone, false},
	} {
		if got := domain.JoinsPredecessorLineage(tc.next); got != tc.want {
			t.Errorf("%s: joins = %v, want %v", name, got, tc.want)
		}
	}
}
