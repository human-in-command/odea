package orchestration

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/domain"
)

// spawnDriftParams is what a spawn action asked the session to run on.
type spawnDriftParams struct {
	Tool      string `json:"tool"`
	Model     string `json:"model"`
	Reasoning string `json:"reasoning"`
	Effort    string `json:"effort"`
	Level     string `json:"level"`
	Rank      int    `json:"rank"`
}

// launchDrift is a mismatch found between a session and its launch.
type launchDrift struct {
	sess         domain.SessionDetail
	act          domain.Action
	drift        domain.LaunchConfigDrift
	tool         string
	level        string
	reqModel     string
	appliedModel string
}

// maybeRecordLaunchConfigDrift checks whether the first non-empty model or
// reasoning report for an Odea-launched session differs from the values
// requested in its spawn action, and records at most one config_drift incident
// per session.
func (s *Service) maybeRecordLaunchConfigDrift(
	ctx context.Context,
	actor domain.Actor,
	it ConnectorSessionMetricInput,
	prevModel, prevReasoning string,
	now time.Time,
) {
	if s.incidents == nil {
		return
	}
	appliedModel, appliedReasoning, first := domain.AppliedLaunchSettings(prevModel, prevReasoning, it.Model, it.Reasoning)
	if !first {
		return
	}
	found, ok := s.findLaunchDrift(ctx, it, appliedModel, appliedReasoning)
	if !ok {
		return
	}
	s.recordLaunchDrift(ctx, actor, found, now)
}

// findLaunchDrift compares the applied settings with the session's spawn action.
func (s *Service) findLaunchDrift(ctx context.Context, it ConnectorSessionMetricInput, appliedModel, appliedReasoning string) (launchDrift, bool) {
	sess, err := s.sessions.GetSessionByID(ctx, it.SessionID)
	if err != nil {
		return launchDrift{}, false
	}
	act, err := s.stores.SpawnActions.FindSpawnActionForSession(ctx, sess.ID, sess.MachineID, sess.SessionKey)
	if err != nil {
		return launchDrift{}, false
	}
	var params spawnDriftParams
	if len(act.Parameters) > 0 {
		_ = json.Unmarshal(act.Parameters, &params)
	}

	reqModel := strings.TrimSpace(params.Model)
	reqEffort := strings.TrimSpace(params.Reasoning)
	if reqEffort == "" {
		reqEffort = strings.TrimSpace(params.Effort)
	}
	tool := strings.TrimSpace(it.Tool)
	if tool == "" {
		tool = strings.TrimSpace(params.Tool)
	}
	if tool == "" {
		tool = domain.InferSessionTool(sess.Adapter, sess.AgentType)
	}

	drift := domain.DetectLaunchConfigDrift(tool, reqModel, reqEffort, appliedModel, appliedReasoning)
	if drift == nil || drift.ExpectedAtMax(params.Level, params.Rank) {
		return launchDrift{}, false
	}
	return launchDrift{
		sess: sess, act: act, drift: *drift, tool: tool, level: strings.TrimSpace(params.Level),
		reqModel: reqModel, appliedModel: appliedModel,
	}, true
}

// launchDriftDetails are the facts of a config drift incident.
type launchDriftDetails struct {
	ActionID        int64  `json:"action_id"`
	AppliedEffort   string `json:"applied_effort"`
	AppliedModel    string `json:"applied_model"`
	EffortDrift     bool   `json:"effort_drift"`
	ModelDrift      bool   `json:"model_drift"`
	RequestedEffort string `json:"requested_effort"`
	RequestedLevel  string `json:"requested_level,omitempty"`
	RequestedModel  string `json:"requested_model"`
	SessionID       int64  `json:"session_id"`
}

func (d launchDrift) details() []byte {
	detailsJSON, _ := json.Marshal(launchDriftDetails{
		ActionID:        d.act.ID,
		AppliedEffort:   d.drift.AppliedEffort,
		AppliedModel:    d.appliedModel,
		EffortDrift:     d.drift.EffortDrift,
		ModelDrift:      d.drift.ModelDrift,
		RequestedEffort: d.drift.RequestedEffort,
		RequestedLevel:  d.level,
		RequestedModel:  d.reqModel,
		SessionID:       d.sess.ID,
	})
	return detailsJSON
}

func (s *Service) recordLaunchDrift(ctx context.Context, actor domain.Actor, found launchDrift, now time.Time) {
	inc := domain.BuildConfigDriftIncident(found.sess, found.drift, found.tool, found.details(), now)
	if _, _, err := s.incidents.RecordOnceForSession(ctx, actor, inc); err != nil && s.logger != nil {
		s.logger.Warn("record launch config drift incident failed",
			"session_id", found.sess.ID,
			"session_code", inc.SessionCode,
			"action_id", found.act.ID,
			"error", err,
		)
	}
}
