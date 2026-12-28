package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

type ConnectorSessionMetricInput struct {
	SessionID    int64
	Tool         string
	Version      string
	Present      map[string]json.RawMessage
	Missing      map[string]json.RawMessage
	MissingKinds map[string]string
	Model        string
	Reasoning    string
	ContextUsed  *int
	ContextMax   *int
	InTurn       *bool
	Nature       string
	MetricState  string
	MetricReason string
	MeasuredFor  *time.Time
}

// ConnectorSessionAck reports acceptance or refusal of one session metric or activity item.
type ConnectorSessionAck struct {
	SessionID            int64
	Taken                bool
	Code                 domain.ConnectorAckCode
	Reason               string
	AutoHandoffTriggered bool
	ObservedCompactions  []int64
}

func (s *Service) PutConnectorSessionMetrics(
	ctx context.Context,
	actor domain.Actor,
	items []ConnectorSessionMetricInput,
) ([]ConnectorSessionAck, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return nil, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may push session metrics.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	now := s.clock.Now().UTC()
	autoCfg := s.autoSuccessorConfig(ctx, actor.UserID)
	// Phase 1: one read for the whole batch, then per-item ownership checks.
	guards, err := s.loadConnectorGuards(ctx, sessionIDsOf(items, func(it ConnectorSessionMetricInput) int64 { return it.SessionID }))
	if err != nil {
		return nil, err
	}
	var insts []domain.Installation
	if s.stores.Installations != nil && needsMetricAccountBinding(items, actor.MachineID, guards) {
		insts, err = s.stores.Installations.ListInstallationsByMachine(ctx, actor.MachineID)
		if err != nil {
			return nil, err
		}
	}
	acks, work, recs := prepareConnectorSessionMetrics(items, actor.MachineID, guards, insts, now)
	// Phase 2: one transaction (one commit) for every accepted session.
	observed, err := s.persistConnectorSessionMetricsTx(ctx, recs, work, now)
	if err != nil {
		return nil, err
	}
	// Phase 3: presence and automatic handoff, per accepted session.
	for i, w := range work {
		if w == nil {
			continue
		}
		acks[i] = s.processConnectorMetricWorkItem(ctx, actor, w, autoCfg, observed[w.it.SessionID], now)
	}
	if len(acks) > 0 {
		s.publishUIEvent(ctx, actor.UserID, domain.LiveSessionMetrics{
			MachineID: actor.MachineID,
			Sessions:  s.liveSessionValues(ctx, acks, now),
		})
	}
	return acks, nil
}

type connectorSessionMetricWork struct {
	it            ConnectorSessionMetricInput
	nature        string
	mState        string
	before        *int
	prevModel     string
	prevReasoning string
}

func normalizeMetricNature(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "fill":
		return "fill"
	case "cumulative":
		return "cumulative"
	default:
		return ""
	}
}

func normalizeMetricState(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "failed":
		return "failed"
	case "ok":
		return "ok"
	case "":
		return ""
	default:
		return "ok"
	}
}

func needsMetricAccountBinding(items []ConnectorSessionMetricInput, machineID int64, guards map[int64]orchestrationports.ConnectorSessionGuard) bool {
	for _, it := range items {
		g, ok := guards[it.SessionID]
		if !ok || g.Ended || g.MachineID != machineID || g.ToolAccountID != nil {
			continue
		}
		if model := strings.TrimSpace(it.Model); model != "" && !domain.IsToolOwnPick(model) {
			return true
		}
	}
	return false
}

func resolveMetricSessionAccount(it ConnectorSessionMetricInput, g orchestrationports.ConnectorSessionGuard, insts []domain.Installation) (*int64, *int64) {
	if g.ToolAccountID != nil || len(insts) == 0 {
		return nil, nil
	}
	model := strings.TrimSpace(it.Model)
	if model == "" || domain.IsToolOwnPick(model) {
		return nil, nil
	}
	inst, ok := findMetricSessionInstallation(it, g, insts)
	if !ok {
		return nil, nil
	}
	var instID *int64
	if g.InstallationID == nil && inst.ID > 0 {
		id := inst.ID
		instID = &id
	}
	return instID, domain.ResolveSessionAccountFromInstallation(model, inst.Accounts, inst.ToolAccountID)
}

func findMetricSessionInstallation(it ConnectorSessionMetricInput, g orchestrationports.ConnectorSessionGuard, insts []domain.Installation) (domain.Installation, bool) {
	if g.InstallationID != nil && *g.InstallationID > 0 {
		for _, inst := range insts {
			if inst.ID == *g.InstallationID {
				return inst, true
			}
		}
	}
	cat := domain.ActiveModelCatalog()
	for _, raw := range []string{it.Tool, g.Adapter, g.AgentType} {
		norm := strings.ToLower(strings.TrimSpace(cat.NormalizeToolAlias(raw)))
		if norm == "" {
			continue
		}
		for _, inst := range insts {
			if strings.EqualFold(cat.NormalizeToolAlias(inst.Tool), norm) {
				return inst, true
			}
		}
	}
	return domain.Installation{}, false
}

func resolveConnectorContextMax(model string, ctxMax *int) (*int, *string, *string, *string) {
	if ctxMax != nil && *ctxMax > 0 {
		return ctxMax, nil, nil, nil
	}
	win := domain.ResolveContextWindow(model, ctxMax, nil)
	if win.Value != nil {
		v := *win.Value
		return &v, &win.Source, &win.Reliability, &win.Note
	}
	return nil, nil, nil, nil
}

func prepareConnectorSessionMetrics(items []ConnectorSessionMetricInput, machineID int64, guards map[int64]orchestrationports.ConnectorSessionGuard, insts []domain.Installation, now time.Time) ([]ConnectorSessionAck, []*connectorSessionMetricWork, []domain.SessionMetricRecord) {
	acks := make([]ConnectorSessionAck, len(items))
	work := make([]*connectorSessionMetricWork, len(items))
	recs := make([]domain.SessionMetricRecord, 0, len(items))
	for i, it := range items {
		if ack, refused := refuseConnectorItem(it.SessionID, machineID, guards); refused {
			acks[i] = ack
			continue
		}
		g := guards[it.SessionID]
		instID, accID := resolveMetricSessionAccount(it, g, insts)
		nature := normalizeMetricNature(it.Nature)
		mState := normalizeMetricState(it.MetricState)
		capsJSON := marshalSessionCapabilities(it.Present, it.Missing, it.MissingKinds, it.Version)
		measuredAt := now
		ctxMaxVal, ctxMaxSource, ctxMaxRel, ctxMaxNote := resolveConnectorContextMax(it.Model, it.ContextMax)
		recs = append(recs, domain.SessionMetricRecord{
			SessionID:             it.SessionID,
			ContextUsed:           it.ContextUsed,
			ContextMax:            ctxMaxVal,
			ContextMaxSource:      ctxMaxSource,
			ContextMaxReliability: ctxMaxRel,
			ContextMaxNote:        ctxMaxNote,
			Nature:                nature,
			MetricState:           mState,
			MetricReason:          strings.TrimSpace(it.MetricReason),
			MeasuredAt:            &measuredAt,
			MeasuredFor:           it.MeasuredFor,
			Model:                 strings.TrimSpace(it.Model),
			Reasoning:             strings.TrimSpace(it.Reasoning),
			Capabilities:          capsJSON,
			InTurn:                it.InTurn,
			InstallationID:        instID,
			ToolAccountID:         accID,
		})
		work[i] = &connectorSessionMetricWork{
			it:            it,
			nature:        nature,
			mState:        mState,
			before:        g.ContextUsed,
			prevModel:     g.Model,
			prevReasoning: g.Reasoning,
		}
	}
	return acks, work, recs
}

func (s *Service) persistConnectorSessionMetricsTx(ctx context.Context, recs []domain.SessionMetricRecord, work []*connectorSessionMetricWork, now time.Time) (map[int64][]int64, error) {
	observed := make(map[int64][]int64)
	if len(recs) == 0 {
		return observed, nil
	}
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.upsertSessionMetricsMany(txCtx, recs); err != nil {
			return err
		}
		return s.completeMetricWorkCompactionsInTx(txCtx, work, observed, now)
	})
	if err != nil {
		return nil, err
	}
	return observed, nil
}

func metricWorkCompactionCandidate(w *connectorSessionMetricWork) bool {
	return w != nil && w.before != nil && *w.before > 0 &&
		w.it.ContextUsed != nil && w.nature != "cumulative" &&
		float64(*w.it.ContextUsed) < float64(*w.before)*0.5
}

func (s *Service) completeMetricWorkCompactionsInTx(txCtx context.Context, work []*connectorSessionMetricWork, observed map[int64][]int64, now time.Time) error {
	for _, w := range work {
		if !metricWorkCompactionCandidate(w) {
			continue
		}
		closedIDs, cErr := s.stores.Compactions.CompleteOpenCompactionsForSession(txCtx, w.it.SessionID, *w.before, *w.it.ContextUsed, now)
		if cErr != nil {
			return cErr
		}
		observed[w.it.SessionID] = closedIDs
	}
	return nil
}

func (s *Service) processConnectorMetricWorkItem(ctx context.Context, actor domain.Actor, w *connectorSessionMetricWork, autoCfg domain.UserAutoSuccessorConfig, observedCompactions []int64, now time.Time) ConnectorSessionAck {
	it := w.it
	if it.InTurn != nil {
		inTurn := *it.InTurn
		s.mergeSessionPresence(ctx, it.SessionID, now, func(p *ports.SessionPresence) {
			v := inTurn
			p.InTurn = &v
			if inTurn {
				markSessionPresenceBusy(p, now)
			}
		})
	}
	s.maybeRecordLaunchConfigDrift(ctx, actor, it, w.prevModel, w.prevReasoning, now)
	autoTriggered := s.maybeTriggerAutoHandoff(ctx, actor, it, w.nature, w.mState, autoCfg, now)
	if it.InTurn != nil && !*it.InTurn {
		// Turn end observed: a session that received its handoff signal in
		// the same lot and deposited no note gets its single reminder. The
		// sweeper retries on failure, so a failed attempt stays silent here.
		_, _ = s.MaybeSendHandoffNoteReminder(ctx, it.SessionID)
	}
	return ConnectorSessionAck{
		SessionID:            it.SessionID,
		Taken:                true,
		AutoHandoffTriggered: autoTriggered,
		ObservedCompactions:  observedCompactions,
	}
}

// autoSuccessorConfig reads the automatic successor settings. When they cannot
// be read, no handoff is decided for this push: the next one reads them again.
func (s *Service) autoSuccessorConfig(ctx context.Context, userID int64) domain.UserAutoSuccessorConfig {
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

func (s *Service) maybeTriggerAutoHandoff(ctx context.Context, actor domain.Actor, it ConnectorSessionMetricInput, nature, mState string, autoCfg domain.UserAutoSuccessorConfig, now time.Time) bool {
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

func (s *Service) autoHandoffBlocked(ctx context.Context, it ConnectorSessionMetricInput, guard domain.AutoHandoffGuard, now time.Time) bool {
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
