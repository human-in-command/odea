package session

import (
	"context"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

func (h *Handler) handleGetSessionCapabilities(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		httpx.WriteError(w, r, h.deps.Logger, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required.",
			"Provide a valid session, machine, or operator credential.",
		))
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.Sessions == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeServiceUnavailable,
			"Session service is unavailable.",
			"Retry the request shortly.",
		))
		return
	}
	now := h.deps.Clock.Now().UTC()

	snap, err := h.deps.Sessions.GetSessionCapabilitiesSnapshot(r.Context(), actor, sessionID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	row := snap.Row
	handle := row.AgentName + "@" + row.MachineName
	caps, declObj, sourceVal := httpx.BuildSessionEffectiveCapabilitiesFull(httpx.EffectiveCapabilitiesInput{
		SessionCaps:      row.CapabilitiesRaw,
		InstallationCaps: row.InstallationCapsRaw,
		MachineCaps:      row.MachineCapsRaw,
		AccountCaps:      snap.Account.CapabilitiesRaw,
		HasAccount:       snap.HasAccount,
		EndedAt:          row.EndedAt,
		Deliverer:        row.Deliverer,
	})

	wakeupObj := buildSessionWakeupSummary(row.WakeMode, row.EndedAt, row.Deliverer, caps)
	inTurn := h.lookupSessionInTurn(r.Context(), row.SessionID)
	instModels := buildDeclaredModelsMapFromRaw(row.MachineID, snap.DeclaredModelsRaw)

	metricsView := httpx.BuildSessionMetricsView(now, httpx.SessionMetricsInput{
		Model:          row.Model,
		AgentType:      row.AgentType,
		ContextUsed:    row.ContextUsed,
		ContextMax:     row.ContextMax,
		Nature:         row.MetricNature,
		State:          row.MetricState,
		Reason:         row.MetricReason,
		MeasuredAt:     row.MeasuredAt,
		MeasuredFor:    row.MeasuredFor,
		InTurn:         inTurn,
		LastSeenAt:     &row.LastSeenAt,
		DeclaredModels: httpx.LookupDeclaredModelsForSession(instModels, row.MachineID, row.AgentType),
	})

	var seatOut *apiv3.SessionSeat
	if snap.Seat != nil {
		seatOut = &apiv3.SessionSeat{
			CrewID:        snap.Seat.CrewID,
			CrewName:      snap.Seat.CrewName,
			StructureID:   snap.Seat.StructureID,
			StructureName: snap.Seat.StructureName,
			Key:           snap.Seat.Key,
			Name:          snap.Seat.Name,
		}
	}

	httpx.WriteJSON(w, http.StatusOK, sessionCapabilitiesResponse{
		AgentType:         row.AgentType,
		Capabilities:      caps,
		Code:              row.Code,
		Declaration:       declObj,
		Effort:            buildSessionEffortSummary(row.Reasoning),
		Handle:            handle,
		Launched:          buildSessionLaunchedSummary(snap.Launched),
		Metrics:           metricsView,
		Quota:             buildSessionQuotaSummary(snap.HasAccount, snap.Account, snap.Quotas),
		Seat:              seatOut,
		SessionID:         row.SessionID,
		Source:            capabilitiesSourcePtr(sourceVal),
		Usage:             buildSessionUsageSummary(row),
		VocabularyVersion: 2,
		Waiting:           nil,
		WakeMode:          row.WakeMode,
		Wakeup:            wakeupObj,
	})
}

func (h *Handler) lookupSessionInTurn(ctx context.Context, sessionID int64) *bool {
	if !h.deps.HasOrchestration {
		return nil
	}
	presences := httpx.GetSessionPresences(ctx, h.deps.Ephemeral, []int64{sessionID})
	if presences == nil {
		return nil
	}
	if p, ok := presences[sessionID]; ok {
		return p.InTurn
	}
	return nil
}

func buildDeclaredModelsMapFromRaw(machineID int64, rows []sessionports.InstallationDeclaredModelsRow) map[httpx.MachineToolKey][]httpx.DeclaredModelWindow {
	out := make(map[httpx.MachineToolKey][]httpx.DeclaredModelWindow, len(rows))
	for _, item := range rows {
		if parsed := httpx.ParseDeclaredModelsJSON(item.ModelsRaw); len(parsed) > 0 {
			out[httpx.MachineToolKey{MachineID: machineID, Tool: item.Tool}] = parsed
		}
	}
	return out
}

func buildSessionWakeupSummary(wakeMode domain.WakeMode, endedAt *time.Time, deliverer *string, caps map[string]httpx.CapabilityEntryJSON) sessionWakeupSummaryJSON {
	hasDeliverer := endedAt == nil && deliverer != nil && *deliverer == "connector"
	wakeSource := "declaration"
	wakeReason := "no active push deliverer"
	wakeYes := hasDeliverer
	if endedAt != nil {
		wakeSource = "ended"
		wakeReason = "session has ended"
		wakeYes = false
	} else if wc, ok := caps["odea/session.wake.push"]; ok {
		switch wc.State {
		case "yes":
			wakeYes = true
			wakeSource = "connector"
			wakeReason = "delivered by connector"
		case "no":
			r := wc.ReasonText()
			if wc.ReasonCode != nil && domain.NoticeCodeFromConnectorReason(*wc.ReasonCode) != "" {
				r = *wc.ReasonCode
			}
			if r != "" {
				wakeYes = false
				wakeSource = "connector"
				wakeReason = r
			}
		}
	}
	return sessionWakeupSummaryJSON{
		Mode:   wakeMode,
		Reason: wakeReason,
		Source: domain.WakeupSource(wakeSource),
		Yes:    wakeYes,
	}
}

func capabilitiesSourcePtr(s *string) *domain.CapabilitiesSource {
	if s == nil {
		return nil
	}
	v := domain.CapabilitiesSource(*s)
	return &v
}

func buildSessionUsageSummary(row sessionports.SessionCapabilitiesRow) *sessionUsageSummaryJSON {
	if row.TokensInput == nil && row.TokensOutput == nil &&
		row.TokensCacheRead == nil && row.TokensCacheWrite == nil &&
		row.TokensRequestCount == nil {
		return nil
	}
	return &sessionUsageSummaryJSON{
		At:                httpx.NullableTimeStr(row.TokensAt),
		CacheRead:         httpx.DerefInt64Ptr(row.TokensCacheRead),
		CacheWrite:        row.TokensCacheWrite,
		CacheWriteMeasure: apiv3.MeasureStateOf(row.TokensCacheWrite != nil),
		Input:             httpx.DerefInt64Ptr(row.TokensInput),
		Output:            httpx.DerefInt64Ptr(row.TokensOutput),
		Requests:          row.TokensRequestCount,
		RequestsMeasure:   apiv3.MeasureStateOf(row.TokensRequestCount != nil),
	}
}

func buildSessionEffortSummary(reasoning *string) *sessionEffortSummaryJSON {
	if reasoning == nil || strings.TrimSpace(*reasoning) == "" {
		return nil
	}
	return &sessionEffortSummaryJSON{
		Level:  strings.TrimSpace(*reasoning),
		Source: "measured",
	}
}

func buildSessionQuotaSummary(hasAccount bool, acc sessionports.SessionToolAccountSummary, rows []sessionports.SessionQuotaRow) *sessionQuotaSummaryJSON {
	if !hasAccount {
		return nil
	}
	type qEntry struct {
		measuredAt time.Time
		payload    sessionQuotaWindowJSON
	}
	byKey := make(map[string]qEntry)
	keys := make([]string, 0)
	for _, q := range rows {
		normSc := strings.ToLower(strings.TrimSpace(q.Scope))
		normW := q.WindowName
		k := normSc + "\x00" + normW
		item := qEntry{
			measuredAt: q.MeasuredAt.UTC(),
			payload: sessionQuotaWindowJSON{
				MeasuredAt:  q.MeasuredAt.UTC().Format(time.RFC3339Nano),
				ResetsAt:    httpx.NullableTimeStr(q.ResetsAt),
				Scope:       normSc,
				Unit:        domain.QuotaUnit(httpx.QuotaUnit(normW)),
				Utilization: q.Utilization,
				Window:      normW,
			},
		}
		if prev, ok := byKey[k]; !ok {
			byKey[k] = item
			keys = append(keys, k)
		} else if item.measuredAt.After(prev.measuredAt) {
			byKey[k] = item
		}
	}
	wins := make([]sessionQuotaWindowJSON, 0, len(keys))
	for _, k := range keys {
		wins = append(wins, byKey[k].payload)
	}
	return &sessionQuotaSummaryJSON{
		Provider:    acc.Provider,
		ToolAccount: acc.Label,
		Windows:     wins,
	}
}

func buildSessionLaunchedSummary(rows []sessionports.SessionLaunchedActionRow) []sessionLaunchedItemJSON {
	launched := make([]sessionLaunchedItemJSON, 0, len(rows))
	for _, act := range rows {
		var threadObj *sessionLaunchedThreadJSON
		if act.ThreadID != nil && *act.ThreadID > 0 {
			threadObj = &sessionLaunchedThreadJSON{
				ID:      *act.ThreadID,
				Subject: httpx.DerefStrPtr(act.ThreadSubject),
			}
		}
		lastActivity := act.RequestedAt.UTC()
		if act.LastActivityAt != nil && act.LastActivityAt.After(lastActivity) {
			lastActivity = act.LastActivityAt.UTC()
		}
		launched = append(launched, sessionLaunchedItemJSON{
			ActionID:     act.ActionID,
			Code:         act.TargetCode,
			Declared:     act.TargetSessionID != nil && *act.TargetSessionID > 0,
			LastActivity: lastActivity.Format(time.RFC3339Nano),
			Role:         act.TargetRole,
			SessionID:    act.TargetSessionID,
			Since:        act.RequestedAt.UTC().Format(time.RFC3339Nano),
			Thread:       threadObj,
		})
	}
	return launched
}
