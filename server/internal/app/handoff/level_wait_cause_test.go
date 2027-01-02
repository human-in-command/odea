package handoff

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type recordedWaitCauseRepo struct {
	*levelWaitRepo
	causes       map[int64]domain.HandoffWaitCause
	waitingLines []string
}

func (r *recordedWaitCauseRepo) RecordHandoffWaitCause(_ context.Context, handoffID int64, cause domain.HandoffWaitCause, since time.Time) error {
	if r.causes == nil {
		r.causes = map[int64]domain.HandoffWaitCause{}
	}
	r.causes[handoffID] = cause
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			h.WaitCause = cause
			if h.WaitingSince == nil {
				s := since
				h.WaitingSince = &s
			}
			r.handoffs[sid] = h
		}
	}
	return nil
}

func (r *recordedWaitCauseRepo) PostHandoffStageLines(_ context.Context, sessionID int64, content string, _ []byte, _ time.Time) ([]domain.HandoffTransferredThread, error) {
	if strings.Contains(content, "waits") {
		r.signals = append(r.signals, sessionID)
		r.waitingLines = append(r.waitingLines, content)
	}
	return nil, nil
}

func TestWaitingHandoffRecordsRealCauseWhenLevelsUnread(t *testing.T) {
	svc, baseRepo, sess := levelWaitService(t, domain.SeatLevels{})
	repo := &recordedWaitCauseRepo{levelWaitRepo: baseRepo}
	svc.stores.HandoffWaitCauses = repo
	svc.stores.WarmHibernate = repo
	svc.gestures = unreadLevels{}
	waiting := waitingHandoff(svc, baseRepo, false)

	handoff, action, err := svc.DepositHandoffNote(context.Background(), waitingActor(sess), sess.ID, "the note")
	if err != nil || action.ID != 0 || !handoff.WaitsForLevels || handoff.WaitCause != domain.HandoffWaitLevelsUnread {
		t.Fatalf("deposit with unread levels: handoff=%+v action=%d err=%v", handoff, action.ID, err)
	}
	if repo.causes[waiting.ID] != domain.HandoffWaitLevelsUnread {
		t.Fatalf("recorded cause = %q, want %q", repo.causes[waiting.ID], domain.HandoffWaitLevelsUnread)
	}

	past := svc.clock.Now().UTC().Add(-2 * time.Hour)
	stored := repo.handoffs[sess.ID]
	stored.WaitingSince = &past
	repo.handoffs[sess.ID] = stored
	entry := domain.AutoHandoffQueueEntry{SessionID: sess.ID, OwnerUserID: 1}
	_, advance, err := svc.processQueuedAutoHandoffEntry(context.Background(), 1, domain.UserAutoSuccessorConfig{}, nil, nil, entry, svc.clock.Now())
	if err != nil || !advance {
		t.Fatalf("processQueuedAutoHandoffEntry = (advance=%v, err=%v)", advance, err)
	}
	if len(repo.waitingLines) != 1 || !strings.Contains(repo.waitingLines[0], "seat levels could not be read") {
		t.Fatalf("waiting lines = %v, want real cause (seat levels could not be read)", repo.waitingLines)
	}
}
