package orchestration

import (
	"context"
	"log/slog"
	"time"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func (s *Service) handleInTurnAutoHandoffNotice(
	ctx context.Context,
	it runtimeapp.ConnectorSessionMetricInput,
	eval domain.AutoHandoffTriggerEval,
	now time.Time,
) {
	if s.stores.AutoHandoffNotices == nil || s.stores.HandoffRelay == nil || s.sessions == nil {
		return
	}
	if eval.SkipReason == "under_threshold" || eval.SkipReason == "disabled" || eval.SkipReason == "no_threshold" {
		s.clearInTurnAutoHandoffNotice(ctx, it.SessionID, eval.SkipReason)
		return
	}
	if eval.SkipReason != "in_turn" || it.ContextUsed == nil {
		return
	}
	guard, gErr := s.stores.HandoffRelay.GetSessionAutoHandoffGuard(ctx, it.SessionID)
	if gErr != nil {
		return
	}
	dec, cErr := s.handoffReturnCooldown(ctx, it.SessionID, it.ContextUsed, &eval.EffectiveThreshold)
	if cErr != nil {
		return
	}
	onCooldown, onRefusalCooldown := s.autoHandoffSessionCooldowns(ctx, it.SessionID, now)
	switch domain.DecideAutoHandoffNotice(eval, guard, onCooldown, onRefusalCooldown, dec.Active, now) {
	case domain.AutoHandoffNoticeClear:
		s.clearInTurnAutoHandoffNotice(ctx, it.SessionID, "session_blocked")
	case domain.AutoHandoffNoticeSend:
		s.sendInTurnAutoHandoffNotice(ctx, it.SessionID, guard.OwnerUserID, *it.ContextUsed, eval.EffectiveThreshold, now)
	}
}

func (s *Service) clearInTurnAutoHandoffNotice(ctx context.Context, sessionID int64, reason string) {
	if err := s.stores.AutoHandoffNotices.ClearAutoHandoffNotice(ctx, sessionID); err != nil {
		s.deferredLogger().Warn("clear auto handoff notice failed",
			slog.Int64("session_id", sessionID), slog.String("reason", reason), slog.String("error", err.Error()))
	}
}

func (s *Service) sendInTurnAutoHandoffNotice(
	ctx context.Context,
	sessionID, ownerUserID int64,
	ctxUsed, effectiveThreshold int,
	now time.Time,
) {
	sess, err := s.sessions.GetSessionByID(ctx, sessionID)
	if err != nil || sess.EndedAt != nil {
		return
	}
	var (
		claimed bool
		bcID    int64
	)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		claimed, txErr = s.stores.AutoHandoffNotices.ClaimAutoHandoffNotice(txCtx, domain.AutoHandoffNotice{
			SessionID:          sessionID,
			OwnerUserID:        ownerUserID,
			EffectiveThreshold: effectiveThreshold,
			ContextUsed:        ctxUsed,
			NoticedAt:          now,
		})
		if txErr != nil || !claimed {
			return txErr
		}
		sid := sess.ID
		line := domain.HandoffAutoInTurnNotice(ctxUsed, effectiveThreshold)
		bcID, txErr = s.stores.HandoffRelay.InsertSessionBreadcrumb(txCtx, sess.AgentID, &sid, domain.BreadcrumbKindSignal, line, now)
		return txErr
	})
	if err != nil {
		s.deferredLogger().Warn("in-turn auto handoff notice failed",
			slog.Int64("session_id", sessionID), slog.String("error", err.Error()))
		return
	}
	if !claimed || s.bus == nil || sess.MachineID <= 0 {
		return
	}
	sid := sess.ID
	ev, _ := ports.NewEvent(domain.LiveBreadcrumbCreated{BreadcrumbID: bcID, SessionID: &sid}, "", now)
	_ = s.bus.Publish(ctx, shared.MachineDeliveryChannel(sess.MachineID), ev)
}
