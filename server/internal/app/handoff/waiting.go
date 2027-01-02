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

func (s *Service) keepWaitingNoteTx(ctx context.Context, sess domain.SessionDetail, handoffID int64, note string, now time.Time) (domain.Handoff, []domain.HandoffTransferredThread, error) {
	kept, err := s.stores.AutoHandoffQueue.KeepHandoffNote(ctx, handoffID, note, now)
	if err != nil {
		return domain.Handoff{}, nil, err
	}
	lines, err := s.postHandoffNoteDepositedLinesTx(ctx, kept, sess, false, now)
	if err != nil {
		return domain.Handoff{}, nil, err
	}
	if _, err := s.stores.AutoHandoffQueue.EnqueueAutoHandoff(ctx, sess.ID, sess.OwnerUserID, now); err != nil {
		return domain.Handoff{}, nil, err
	}
	return kept, lines, nil
}

func (s *Service) depositWaitingNote(ctx context.Context, sess domain.SessionDetail, handoff domain.Handoff, note string, now time.Time) (domain.Handoff, domain.Action, error) {
	var kept domain.Handoff
	var lines []domain.HandoffTransferredThread
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		kept, lines, err = s.keepWaitingNoteTx(txCtx, sess, handoff.ID, note, now)
		return err
	})
	if err != nil {
		return domain.Handoff{}, domain.Action{}, err
	}
	kept.WaitsForLevels = true
	s.publishHandoffStageLines(ctx, kept.ID, lines, now)
	return kept, domain.Action{}, nil
}

func (s *Service) signalLongWait(ctx context.Context, sess domain.SessionDetail, handoff domain.Handoff, now time.Time) {
	if s.ephemeral == nil || now.Sub(handoff.RequestedAt) < levelWaitSignalAfter {
		return
	}
	key := fmt.Sprintf("handoff_level_wait:%d", handoff.ID)
	if _, isSaid, err := s.ephemeral.GetKV(ctx, key); err != nil || isSaid {
		return
	}
	lines, err := s.postHandoffWaitingLines(ctx, handoff, sess, now)
	if err != nil {
		s.deferredLogger().Warn("say a handoff waits for a level failed", slog.Int64("handoff_id", handoff.ID), slog.String("error", err.Error()))
		return
	}
	s.publishHandoffStageLines(ctx, handoff.ID, lines, now)
	_ = s.ephemeral.SetKV(ctx, key, []byte(now.Format(time.RFC3339)), levelWaitSignalKept)
}
