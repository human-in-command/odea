package runtime

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	runtimeports "odea/server/internal/ports/runtime"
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
	autoCfg := s.handoffs.AutoSuccessorConfig(ctx, actor.UserID)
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

func needsMetricAccountBinding(items []ConnectorSessionMetricInput, machineID int64, guards map[int64]runtimeports.ConnectorSessionGuard) bool {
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

func resolveMetricSessionAccount(it ConnectorSessionMetricInput, g runtimeports.ConnectorSessionGuard, insts []domain.Installation) (*int64, *int64) {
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

func findMetricSessionInstallation(it ConnectorSessionMetricInput, g runtimeports.ConnectorSessionGuard, insts []domain.Installation) (domain.Installation, bool) {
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

func ResolveConnectorContextMax(model string, ctxMax *int) (*int, *string, *string, *string) {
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

func prepareConnectorSessionMetrics(items []ConnectorSessionMetricInput, machineID int64, guards map[int64]runtimeports.ConnectorSessionGuard, insts []domain.Installation, now time.Time) ([]ConnectorSessionAck, []*connectorSessionMetricWork, []domain.SessionMetricRecord) {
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
		ctxMaxVal, ctxMaxSource, ctxMaxRel, ctxMaxNote := ResolveConnectorContextMax(it.Model, it.ContextMax)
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
	s.launches.MaybeRecordLaunchConfigDrift(ctx, actor, it, w.prevModel, w.prevReasoning, now)
	autoTriggered := s.handoffs.MaybeTriggerAutoHandoff(ctx, actor, it, w.nature, w.mState, autoCfg, now)
	if it.InTurn != nil && !*it.InTurn {
		// Turn end observed: a session that received its handoff signal in
		// the same lot and deposited no note gets its single reminder.
		_, _ = s.handoffs.MaybeSendHandoffNoteReminder(ctx, it.SessionID) // best effort: the sweeper retries on failure
	}
	return ConnectorSessionAck{
		SessionID:            it.SessionID,
		Taken:                true,
		AutoHandoffTriggered: autoTriggered,
		ObservedCompactions:  observedCompactions,
	}
}
