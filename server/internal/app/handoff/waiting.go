package handoff

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"odea/server/internal/domain"
)

const (
	levelWaitSignalAfter = time.Hour
	levelWaitSignalKept  = 30 * 24 * time.Hour
)

func (s *Service) keepWaitingNoteTx(ctx context.Context, sess domain.SessionDetail, handoffID int64, note string, cause domain.HandoffWaitCause, now time.Time) (domain.Handoff, []domain.HandoffTransferredThread, error) {
	kept, err := s.stores.AutoHandoffQueue.KeepHandoffNote(ctx, handoffID, note, now)
	if err != nil {
		return domain.Handoff{}, nil, err
	}
	if err := s.recordHandoffWaitCause(ctx, handoffID, cause, now); err != nil {
		return domain.Handoff{}, nil, err
	}
	kept.WaitCause = cause
	kept.WaitingSince = &now
	lines, err := s.postHandoffNoteDepositedLinesTx(ctx, kept, sess, false, now)
	if err != nil {
		return domain.Handoff{}, nil, err
	}
	if _, err := s.stores.AutoHandoffQueue.EnqueueAutoHandoff(ctx, sess.ID, sess.OwnerUserID, now); err != nil {
		return domain.Handoff{}, nil, err
	}
	return kept, lines, nil
}

func (s *Service) depositWaitingNote(ctx context.Context, sess domain.SessionDetail, handoff domain.Handoff, note string, cause domain.HandoffWaitCause, now time.Time) (domain.Handoff, domain.Action, error) {
	var kept domain.Handoff
	var lines []domain.HandoffTransferredThread
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		kept, lines, err = s.keepWaitingNoteTx(txCtx, sess, handoff.ID, note, cause, now)
		return err
	})
	if err != nil {
		return domain.Handoff{}, domain.Action{}, err
	}
	kept.WaitsForLevels = true
	s.publishHandoffStageLines(ctx, kept.ID, lines, now)
	return kept, domain.Action{}, nil
}

func (s *Service) recordHandoffWaitCause(ctx context.Context, handoffID int64, cause domain.HandoffWaitCause, now time.Time) error {
	if s.stores.HandoffWaitCauses == nil || !cause.Valid() {
		return nil
	}
	return s.stores.HandoffWaitCauses.RecordHandoffWaitCause(ctx, handoffID, cause, now)
}

func (s *Service) signalLongWait(ctx context.Context, sess domain.SessionDetail, handoff domain.Handoff, cause domain.HandoffWaitCause, now time.Time) {
	if err := s.recordHandoffWaitCause(ctx, handoff.ID, cause, now); err != nil {
		s.deferredLogger().Warn("record handoff wait cause failed", slog.Int64("handoff_id", handoff.ID), slog.String("error", err.Error()))
	}
	since := handoff.RequestedAt
	if handoff.WaitingSince != nil && !handoff.WaitingSince.IsZero() {
		since = *handoff.WaitingSince
	}
	if s.ephemeral == nil || now.Sub(since) < levelWaitSignalAfter {
		return
	}
	key := fmt.Sprintf("handoff_level_wait:%d", handoff.ID)
	if _, isSaid, err := s.ephemeral.GetKV(ctx, key); err != nil || isSaid {
		return
	}
	lines, err := s.postHandoffWaitingLines(ctx, handoff, sess, cause, now)
	if err != nil {
		s.deferredLogger().Warn("say a handoff waits for a level failed", slog.Int64("handoff_id", handoff.ID), slog.String("error", err.Error()))
		return
	}
	s.publishHandoffStageLines(ctx, handoff.ID, lines, now)
	_ = s.ephemeral.SetKV(ctx, key, []byte(now.Format(time.RFC3339)), levelWaitSignalKept)
}
