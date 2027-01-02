package worker

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

func TestActiveHandoffAbandonDecision_DepositedNoteSurvivesInvoluntaryStop(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	past := now.Add(-2 * time.Hour)
	for _, endReason := range []apiv3.SessionEndReason{
		apiv3.SessionEndSessionLeft,
		apiv3.SessionEndFailed,
		apiv3.SessionEndExpired,
		apiv3.SessionEndDetached,
	} {
		reason, cause, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
			context.Background(),
			workerports.ActiveHandoff{
				State:            domain.HandoffStateNote,
				NoteDeposited:    true,
				SessionEnded:     true,
				SessionEndReason: endReason,
				DueAt:            &past,
			},
			now,
		)
		if reason != "" || cause != "" || silent || skip || rescued {
			t.Errorf("end reason %q: got (%q, %q, %v, %v, %v), want surviving handoff", endReason, reason, cause, silent, skip, rescued)
		}
	}
}

func TestActiveHandoffAbandonDecision_DepositedNoteCancelledOnIntentionalStop(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	for _, endReason := range []apiv3.SessionEndReason{
		apiv3.SessionEndStopRequested,
		apiv3.SessionEndTokenRevoked,
	} {
		reason, cause, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
			context.Background(),
			workerports.ActiveHandoff{
				State:            domain.HandoffStateNote,
				NoteDeposited:    true,
				SessionEnded:     true,
				SessionEndReason: endReason,
			},
			now,
		)
		if reason == "" || cause != domain.HandoffAbandonSessionEnded || !silent || skip || rescued {
			t.Errorf("end reason %q: got (%q, %q, %v, %v, %v), want silent cancel", endReason, reason, cause, silent, skip, rescued)
		}
	}
}

func TestActiveHandoffAbandonDecision_UndepositedNoteStillCancelledOnInvoluntaryStop(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	reason, cause, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:            domain.HandoffStateNote,
			NoteDeposited:    false,
			SessionEnded:     true,
			SessionEndReason: apiv3.SessionEndSessionLeft,
		},
		now,
	)
	if reason == "" || cause != domain.HandoffAbandonSessionEnded || !silent || skip || rescued {
		t.Errorf("undeposited note: got (%q, %q, %v, %v, %v), want silent cancel", reason, cause, silent, skip, rescued)
	}
}
