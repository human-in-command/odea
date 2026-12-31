package handoff

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// AutoSuccessorConfig reads the automatic successor settings. When they cannot
// be read, no handoff is decided for this push: the next one reads them again.
func (s *Service) AutoSuccessorConfig(ctx context.Context, userID int64) domain.UserAutoSuccessorConfig {
	cfg, err := s.stores.ConnectorTelemetry.GetUserAutoSuccessorConfig(ctx, userID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		s.deferredLogger().Warn("auto successor settings unread, no handoff decided",
			slog.Int64("user_id", userID), slog.String("error", err.Error()))
		return domain.UserAutoSuccessorConfig{}
	}
	if cfg.Threshold <= 0 {
		cfg.Threshold = domain.DefaultAutoSuccessorThreshold
	}
	return cfg
}

func (s *Service) autoSuccessorConfigForQueue(ctx context.Context, ownerID int64) (domain.UserAutoSuccessorConfig, error) {
	cfg, err := s.stores.ConnectorTelemetry.GetUserAutoSuccessorConfig(ctx, ownerID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.UserAutoSuccessorConfig{}, nil
	}
	if err != nil {
		return domain.UserAutoSuccessorConfig{}, err
	}
	if cfg.Threshold <= 0 {
		cfg.Threshold = domain.DefaultAutoSuccessorThreshold
	}
	return cfg, nil
}

func (s *Service) MaybeTriggerAutoHandoff(ctx context.Context, actor domain.Actor, it runtimeapp.ConnectorSessionMetricInput, nature, mState string, autoCfg domain.UserAutoSuccessorConfig, now time.Time) bool {
	eval := domain.EvaluateAutoHandoffTrigger(domain.AutoHandoffTriggerInput{
		Enabled:         autoCfg.Enabled,
		GlobalThreshold: autoCfg.Threshold,
		ContextUsed:     it.ContextUsed,
		ContextMax:      it.ContextMax,
		Nature:          nature,
		MetricState:     mState,
		InTurn:          it.InTurn != nil && *it.InTurn,
	})
	if !eval.Eligible {
		if s.stores.AutoHandoffQueue != nil && (eval.SkipReason == "under_threshold" || eval.SkipReason == "disabled") {
			if err := s.stores.AutoHandoffQueue.DequeueAutoHandoff(ctx, it.SessionID); err != nil {
				s.deferredLogger().Warn("dequeue ineligible auto handoff failed",
					slog.Int64("session_id", it.SessionID), slog.String("reason", eval.SkipReason), slog.String("error", err.Error()))
			}
		}
		s.handleInTurnAutoHandoffNotice(ctx, it, eval, now)
		return false
	}
	guard, gErr := s.stores.HandoffRelay.GetSessionAutoHandoffGuard(ctx, it.SessionID)
	if gErr != nil {
		return false
	}
	if s.autoHandoffSessionBlocked(ctx, it.SessionID, guard, now) {
		if s.stores.AutoHandoffQueue != nil {
			if err := s.stores.AutoHandoffQueue.DequeueAutoHandoff(ctx, it.SessionID); err != nil {
				s.deferredLogger().Warn("dequeue blocked auto handoff failed",
					slog.Int64("session_id", it.SessionID), slog.String("error", err.Error()))
			}
		}
		return false
	}
	return s.triggerOrQueueAutoHandoff(ctx, actor, it, guard, eval.EffectiveThreshold, now)
}

func (s *Service) autoHandoffBlocked(ctx context.Context, it runtimeapp.ConnectorSessionMetricInput, guard domain.AutoHandoffGuard, now time.Time) bool {
	if s.autoHandoffSessionBlocked(ctx, it.SessionID, guard, now) {
		return true
	}
	if domain.AutoHandoffPaceWaits(guard.LastOwnerAutoAt, now) || s.isAutoHandoffOwnerRateLimited(ctx, guard.OwnerUserID, now) {
		s.deferredLogger().Info("automatic handoff waits for the owner's pace",
			slog.Int64("session_id", it.SessionID), slog.Int64("owner_user_id", guard.OwnerUserID),
			slog.Duration("pace_interval", domain.AutoHandoffPaceInterval))
		return true
	}
	return false
}

func (s *Service) autoHandoffSessionCooldowns(ctx context.Context, sessionID int64, now time.Time) (bool, bool) {
	onCooldown := false
	if s.ephemeral != nil {
		cooldownKey := fmt.Sprintf("auto_handoff_cooldown:%d", sessionID)
		raw, ok, err := s.ephemeral.GetKV(ctx, cooldownKey)
		if err != nil {
			s.deferredLogger().Warn("automatic handoff waits: cooldown read failed",
				slog.Int64("session_id", sessionID), slog.String("error", err.Error()))
		}
		onCooldown = err != nil || (ok && len(raw) > 0)
	}
	onRefusalCooldown := s.isAutoHandoffRefusalOnCooldown(ctx, sessionID, now)
	return onCooldown, onRefusalCooldown
}

func (s *Service) autoHandoffSessionBlocked(ctx context.Context, sessionID int64, guard domain.AutoHandoffGuard, now time.Time) bool {
	onCooldown, onRefusalCooldown := s.autoHandoffSessionCooldowns(ctx, sessionID, now)
	return domain.AutoHandoffSessionBlocked(guard, onCooldown, onRefusalCooldown, now)
}

const autoHandoffRefusalCooldown = 15 * time.Minute

// autoHandoffOwnerKVPrefix keys the ephemeral pace record of one owner.
const autoHandoffOwnerKVPrefix = "auto_handoff_owner_last:"

func (s *Service) logAutoHandoffFailure(sess domain.SessionDetail, ctxUsed, threshold int, contextMax *int, err error) {
	if err == nil {
		return
	}
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	attrs := []any{
		slog.Int64("session_id", sess.ID),
		slog.String("session_code", sess.Code),
		slog.String("agent", sess.AgentName),
		slog.String("machine", sess.MachineName),
		slog.Int("context_used", ctxUsed),
		slog.Int("threshold", threshold),
		slog.String("error", err.Error()),
	}
	if contextMax != nil && *contextMax > 0 {
		attrs = append(attrs, slog.Int("context_max", *contextMax))
	}
	var refusal *domain.Refusal
	if errors.As(err, &refusal) {
		attrs = append(attrs, slog.String("code", string(refusal.Code)))
		logger.Warn("automatic handoff refused", attrs...)
		return
	}
	logger.Error("automatic handoff failed", attrs...)
}

const autoHandoffRefusalUntilKVPrefix = "auto_handoff_refusal_until:"

func (s *Service) isAutoHandoffRefusalOnCooldown(ctx context.Context, sessionID int64, now time.Time) bool {
	if s.ephemeral != nil {
		key := fmt.Sprintf("%s%d", autoHandoffRefusalUntilKVPrefix, sessionID)
		if v, ok, err := s.ephemeral.GetKV(ctx, key); err == nil && ok && len(v) > 0 { // best effort: the in-process record answers
			if until, pErr := time.Parse(time.RFC3339Nano, string(v)); pErr == nil {
				return now.Before(until)
			}
			return true
		}
	}
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	if until, ok := s.autoRefusalUntil[sessionID]; ok && now.Before(until) {
		return true
	}
	return false
}

func (s *Service) recordAutoHandoffRefusalForError(ctx context.Context, sessionID int64, triggerContext, triggerThreshold *int, err error, now time.Time) {
	var guardUntil *time.Time
	var refusal *domain.Refusal
	if errors.As(err, &refusal) && refusal.Code == apiv3.CodeHandoffInProgress {
		if dec, cErr := s.handoffReturnCooldown(ctx, sessionID, triggerContext, triggerThreshold); cErr == nil && dec.Active && !dec.Until.IsZero() {
			u := dec.Until
			guardUntil = &u
		}
	}
	s.recordAutoHandoffRefusalUntil(ctx, sessionID, domain.AutoHandoffRefusalUntil(now, autoHandoffRefusalCooldown, guardUntil), now)
}

func (s *Service) recordAutoHandoffRefusal(ctx context.Context, sessionID int64, now time.Time) {
	s.recordAutoHandoffRefusalUntil(ctx, sessionID, now.Add(autoHandoffRefusalCooldown), now)
}

func (s *Service) recordAutoHandoffRefusalUntil(ctx context.Context, sessionID int64, until, now time.Time) {
	ttl := until.Sub(now)
	if ttl <= 0 {
		return
	}
	if s.ephemeral != nil {
		key := fmt.Sprintf("%s%d", autoHandoffRefusalUntilKVPrefix, sessionID)
		_ = s.ephemeral.SetKV(ctx, key, []byte(until.Format(time.RFC3339Nano)), ttl)
	}
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	if s.autoRefusalUntil == nil {
		s.autoRefusalUntil = make(map[int64]time.Time)
	}
	s.autoRefusalUntil[sessionID] = until
}

// isAutoHandoffOwnerRateLimited reports whether the owner's pace holds at now,
// according to the ephemeral store, then the in-process record.
func (s *Service) isAutoHandoffOwnerRateLimited(ctx context.Context, ownerID int64, now time.Time) bool {
	key := fmt.Sprintf("%s%d", autoHandoffOwnerKVPrefix, ownerID)
	if s.ephemeral != nil {
		if v, ok, err := s.ephemeral.GetKV(ctx, key); err == nil && ok && len(v) > 0 { // best effort: the in-process record answers
			ts, pErr := time.Parse(time.RFC3339Nano, string(v))
			if pErr != nil || domain.AutoHandoffPaceWaits(&ts, now) {
				return true
			}
		}
	}
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	last, ok := s.autoOwnerLast[ownerID]
	return ok && domain.AutoHandoffPaceWaits(&last, now)
}

func (s *Service) recordAutoHandoffOwnerTrigger(ctx context.Context, ownerID int64, now time.Time) {
	if s.ephemeral != nil {
		key := fmt.Sprintf("%s%d", autoHandoffOwnerKVPrefix, ownerID)
		_ = s.ephemeral.SetKV(ctx, key, []byte(now.Format(time.RFC3339Nano)), domain.AutoHandoffPaceInterval)
	}
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	if s.autoOwnerLast == nil {
		s.autoOwnerLast = make(map[int64]time.Time)
	}
	s.autoOwnerLast[ownerID] = now
}
