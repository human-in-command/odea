package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

const (
	DefaultStuckSessionThreshold = 30 * time.Minute
	DefaultStuckFailureWindow    = 10 * time.Minute
	DefaultStuckFailureThreshold = 3
	DefaultStuckAlertCooldown    = 30 * time.Minute
)

var stuckFailureKinds = []string{
	domain.IncidentKindHookFailure,
	domain.IncidentKindEmptyTurn,
	domain.IncidentKindShimError,
}

type StuckSessionConfig struct {
	Threshold        time.Duration
	FailureWindow    time.Duration
	FailureThreshold int
	Cooldown         time.Duration
}

func (c StuckSessionConfig) withDefaults() StuckSessionConfig {
	if c.Threshold <= 0 {
		c.Threshold = DefaultStuckSessionThreshold
	}
	if c.FailureWindow <= 0 {
		c.FailureWindow = DefaultStuckFailureWindow
	}
	if c.FailureThreshold <= 0 {
		c.FailureThreshold = DefaultStuckFailureThreshold
	}
	if c.Cooldown <= 0 {
		c.Cooldown = DefaultStuckAlertCooldown
	}
	return c
}

type stuckCooldownKey struct {
	sessionCode string
	reason      string
}

// notReceivedEpisodeKey identifies one delivery-lag episode: once the
// session's receipts pass the lagging message, a later lag is a new episode.
type notReceivedEpisodeKey struct {
	sessionID int64
	threadID  int64
	messageID int64
}

type messageNotReceivedDetails struct {
	Reason           string `json:"reason"`
	SessionID        int64  `json:"session_id"`
	ThreadID         int64  `json:"thread_id"`
	LaggingMessageID int64  `json:"lagging_message_id"`
	ReceivedUpto     int64  `json:"received_upto"`
	LagSeconds       int    `json:"lag_seconds"`
	MinLagSeconds    int    `json:"min_lag_seconds"`
}

type StuckSessionDetector struct {
	workerRepo   workerports.StuckSessionRepository
	incidentRepo workerports.IncidentStore
	ephemeral    ports.PresenceStore
	clock        ports.Clock
	logger       *slog.Logger
	metrics      workerports.IncidentMetrics
	cfg          StuckSessionConfig

	mu               sync.Mutex
	cooldowns        map[stuckCooldownKey]time.Time
	notReceivedLines map[notReceivedEpisodeKey]time.Time
}

func NewStuckSessionDetector(
	workerRepo workerports.StuckSessionRepository,
	incidentRepo workerports.IncidentStore,
	ephemeral ports.PresenceStore,
	clk ports.Clock,
	logger *slog.Logger,
	metrics workerports.IncidentMetrics,
	cfg StuckSessionConfig,
) *StuckSessionDetector {
	if clk == nil {
		clk = ports.RealClock{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &StuckSessionDetector{
		workerRepo:       workerRepo,
		incidentRepo:     incidentRepo,
		ephemeral:        ephemeral,
		clock:            clk,
		logger:           logger,
		metrics:          metrics,
		cfg:              cfg.withDefaults(),
		cooldowns:        make(map[stuckCooldownKey]time.Time),
		notReceivedLines: make(map[notReceivedEpisodeKey]time.Time),
	}
}

func (d *StuckSessionDetector) Evaluate(ctx context.Context) (int, error) {
	if d == nil || d.incidentRepo == nil {
		return 0, nil
	}
	now := d.clock.Now().UTC()
	emitted := 0

	var open []workerports.ActiveSession
	if d.workerRepo != nil && d.ephemeral != nil {
		var err error
		open, err = d.workerRepo.ListOpenSessionsForStuckCheck(ctx)
		if err != nil {
			return emitted, err
		}
	}

	nBusy, err := d.evaluateBusyTimeouts(ctx, open, now)
	if err != nil {
		return emitted, err
	}
	emitted += nBusy

	nFail, err := d.evaluateRepeatedFailures(ctx, now)
	if err != nil {
		return emitted, err
	}
	emitted += nFail

	nLag, err := d.evaluateMessageNotReceived(ctx, now)
	if err != nil {
		return emitted, err
	}
	emitted += nLag

	d.pruneEndedSessionCooldowns(open)
	return emitted, nil
}

type stuckBusyTimeoutDetails struct {
	Reason           string `json:"reason"`
	SessionID        int64  `json:"session_id"`
	StalledSeconds   int    `json:"stalled_seconds"`
	ThresholdSeconds int    `json:"threshold_seconds"`
	ActivityState    string `json:"activity_state"`
	PulseState       string `json:"pulse_state"`
}

type stuckRepeatedFailuresDetails struct {
	Reason           string `json:"reason"`
	FailureCount     int    `json:"failure_count"`
	FailureThreshold int    `json:"failure_threshold"`
	WindowSeconds    int    `json:"window_seconds"`
}

func (d *StuckSessionDetector) evaluateBusyTimeouts(ctx context.Context, sessions []workerports.ActiveSession, now time.Time) (int, error) {
	if len(sessions) == 0 {
		return 0, nil
	}
	ids := make([]int64, 0, len(sessions))
	for _, s := range sessions {
		ids = append(ids, s.SessionID)
	}
	presences, err := d.ephemeral.GetPresences(ctx, ids)
	if err != nil {
		return 0, err
	}

	emitted := 0
	for _, sess := range sessions {
		p, ok := presences[sess.SessionID]
		if !ok || !isPresenceBusy(p) {
			continue
		}
		stalledFor, stuck := busyStallDuration(sess, p, now, d.cfg.Threshold)
		if !stuck {
			continue
		}
		code := strings.TrimSpace(sess.Code)
		if code == "" {
			code = fmt.Sprintf("session-%d", sess.SessionID)
		}
		tool := domain.InferSessionTool(sess.Adapter, sess.AgentType)
		details, _ := json.Marshal(stuckBusyTimeoutDetails{
			Reason:           domain.StuckReasonBusyTimeout,
			SessionID:        sess.SessionID,
			StalledSeconds:   int(stalledFor.Seconds()),
			ThresholdSeconds: int(d.cfg.Threshold.Seconds()),
			ActivityState:    p.ActivityState,
			PulseState:       p.PulseState,
		})
		msg := fmt.Sprintf(
			"Session %s (%s@%s) appears stuck in busy/working state for %s (threshold %s)",
			code, sess.AgentName, sess.MachineName,
			stalledFor.Truncate(time.Second), d.cfg.Threshold,
		)
		fired, err := d.recordStuckAlert(ctx, now, code, sess.AgentName, sess.MachineName, tool, domain.StuckReasonBusyTimeout, msg, details)
		if err != nil {
			return emitted, err
		}
		if fired {
			emitted++
		}
	}
	return emitted, nil
}

func (d *StuckSessionDetector) evaluateRepeatedFailures(ctx context.Context, now time.Time) (int, error) {
	cutoff := now.Add(-d.cfg.FailureWindow)
	counts, err := d.incidentRepo.CountRecentSessionIncidents(ctx, cutoff, stuckFailureKinds)
	if err != nil {
		return 0, err
	}
	emitted := 0
	for _, row := range counts {
		if row.Count < d.cfg.FailureThreshold {
			continue
		}
		code := strings.TrimSpace(row.SessionCode)
		if code == "" {
			continue
		}
		details, _ := json.Marshal(stuckRepeatedFailuresDetails{
			Reason:           domain.StuckReasonRepeatedFailures,
			FailureCount:     row.Count,
			FailureThreshold: d.cfg.FailureThreshold,
			WindowSeconds:    int(d.cfg.FailureWindow.Seconds()),
		})
		msg := fmt.Sprintf(
			"Session %s recorded %d connector/hook failures within %s",
			code, row.Count, d.cfg.FailureWindow,
		)
		fired, err := d.recordStuckAlert(ctx, now, code, row.Agent, row.Machine, row.Tool, domain.StuckReasonRepeatedFailures, msg, details)
		if err != nil {
			return emitted, err
		}
		if fired {
			emitted++
		}
	}
	return emitted, nil
}

// pruneEndedSessionCooldowns drops the cooldown entries of sessions that are
// no longer open: without it, the map keeps one entry for every session the
// instance has ever alerted about. Repeated failures of a just-ended session
// stay deduplicated by the persisted alert the repository already checks.
func (d *StuckSessionDetector) pruneEndedSessionCooldowns(sessions []workerports.ActiveSession) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.cooldowns) == 0 {
		return
	}
	open := make(map[string]bool, len(sessions))
	for _, s := range sessions {
		code := strings.TrimSpace(s.Code)
		if code == "" {
			code = fmt.Sprintf("session-%d", s.SessionID)
		}
		open[code] = true
	}
	for k := range d.cooldowns {
		if !open[k.sessionCode] {
			delete(d.cooldowns, k)
		}
	}
	openIDs := make(map[int64]bool, len(sessions))
	for _, s := range sessions {
		openIDs[s.SessionID] = true
	}
	for k := range d.notReceivedLines {
		if !openIDs[k.sessionID] {
			delete(d.notReceivedLines, k)
		}
	}
}

func (d *StuckSessionDetector) recordStuckAlert(
	ctx context.Context,
	now time.Time,
	sessionCode, agent, machine, tool, reason, message string,
	details json.RawMessage,
) (bool, error) {
	key := stuckCooldownKey{sessionCode: sessionCode, reason: reason}
	d.mu.Lock()
	if last, ok := d.cooldowns[key]; ok && now.Sub(last) < d.cfg.Cooldown {
		d.mu.Unlock()
		return false, nil
	}
	d.mu.Unlock()

	recent, err := d.incidentRepo.HasRecentStuckAlert(ctx, sessionCode, reason, now.Add(-d.cfg.Cooldown))
	if err != nil {
		return false, err
	}
	if recent {
		d.mu.Lock()
		d.cooldowns[key] = now
		d.mu.Unlock()
		return false, nil
	}

	inc := domain.ConnectorIncident{
		Kind:        domain.IncidentKindSessionStuck,
		Severity:    domain.IncidentSeverityCritical,
		Machine:     strings.TrimSpace(machine),
		Agent:       strings.TrimSpace(agent),
		SessionCode: sessionCode,
		Tool:        strings.TrimSpace(tool),
		Message:     domain.TruncateIncidentMessage(message),
		Details:     domain.TruncateIncidentDetails(details),
		OccurredAt:  now,
		CreatedAt:   now,
	}
	if _, err := d.incidentRepo.InsertIncidents(ctx, []domain.ConnectorIncident{inc}); err != nil {
		return false, err
	}

	d.mu.Lock()
	d.cooldowns[key] = now
	d.mu.Unlock()

	if d.metrics != nil {
		d.metrics.IncStuckSession(reason)
		d.metrics.IncConnectorIncident(domain.IncidentKindSessionStuck, domain.IncidentSeverityCritical)
	}
	d.logger.Warn("stuck agent session detected",
		slog.String("session_code", sessionCode),
		slog.String("agent", agent),
		slog.String("machine", machine),
		slog.String("reason", reason),
		slog.String("message", inc.Message),
	)
	return true, nil
}

func isPresenceBusy(p ports.SessionPresence) bool {
	if p.InTurn != nil && *p.InTurn {
		return true
	}
	state := strings.ToLower(strings.TrimSpace(p.ActivityState))
	if state == "working" || state == "travaille" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(p.PulseState), "alive_busy") {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(p.Presence), "busy") {
		return true
	}
	return false
}

// busyStallDuration reports whether a busy session has exceeded threshold with
// either a stale heartbeat/progress timestamp or an uninterrupted working state
// with no message output.
func busyStallDuration(sess workerports.ActiveSession, p ports.SessionPresence, now time.Time, threshold time.Duration) (time.Duration, bool) {
	// 1. Check heartbeat freshness: if the latest progress timestamp stopped advancing.
	var lastHeartbeat time.Time
	switch {
	case p.ActivityAt != nil && !p.ActivityAt.IsZero():
		lastHeartbeat = p.ActivityAt.UTC()
	case p.LastPulseAt != nil && !p.LastPulseAt.IsZero():
		lastHeartbeat = p.LastPulseAt.UTC()
	case !p.LastSeenAt.IsZero():
		lastHeartbeat = p.LastSeenAt.UTC()
	}
	if !lastHeartbeat.IsZero() {
		if d := now.Sub(lastHeartbeat); d > threshold {
			return d, true
		}
	}

	// 2. Check uninterrupted working state without any message output.
	if p.ActivitySince != nil && !p.ActivitySince.IsZero() {
		sinceDur := now.Sub(p.ActivitySince.UTC())
		if sinceDur > threshold {
			if sess.LastOwnMessageAt == nil || now.Sub(sess.LastOwnMessageAt.UTC()) > threshold {
				return sinceDur, true
			}
		}
	}
	return 0, false
}

// evaluateMessageNotReceived detects open, online sessions whose thread
// receipts stay behind a message of their open thread beyond a few minutes:
// the one delivery fault worth an alert (#1039). A silent session is normal
// and never appears here — candidates come from receipts only. Each confirmed
// episode emits a deduplicated critical session_stuck incident and, at most
// once per episode, a system alert line in the thread.
func (d *StuckSessionDetector) evaluateMessageNotReceived(ctx context.Context, now time.Time) (int, error) {
	if d.workerRepo == nil {
		return 0, nil
	}
	candidates, err := d.workerRepo.ListMessageNotReceivedCandidates(ctx, now, domain.DefaultNotReceivedMaxOnlineAge)
	if err != nil || len(candidates) == 0 {
		return 0, err
	}
	emitted := 0

	// Each session's occupancy is read from its ephemeral presence, exactly
	// like the message screen (buildSessionActivityView), so the detector
	// and the screen share one busy rule and never diverge.
	presences := map[int64]ports.SessionPresence{}
	if d.ephemeral != nil {
		ids := make([]int64, 0, len(candidates))
		for _, c := range candidates {
			ids = append(ids, c.SessionID)
		}
		presences, err = d.ephemeral.GetPresences(ctx, ids)
		if err != nil {
			return 0, err
		}
	}

	for _, c := range candidates {
		p, _ := presences[c.SessionID]
		// The delivery level and occupancy are decided in the domain, sharing
		// one rule with the message screen (deliveryEl). delivered = LaggingMessageID
		// > InboxMsgCursor, same rule as the screen.
		busy := domain.SessionBusy(domain.PresenceFacts{
			InTurn:        p.InTurn,
			ActivityState: p.ActivityState,
			ActivityAt:    p.ActivityAt,
			LastSeenAt:    p.LastSeenAt,
			Background:    p.ActivityBackground,
		}, now)
		level := domain.MessageDeliveryLevel(domain.MessageDeliveryInput{
			MessageID:      c.LaggingMessageID,
			ReceivedUpto:   c.ReceivedUpto,
			ReadsFrom:      0, // candidate is guaranteed > reads_from by the query
			InboxMsgCursor: c.InboxMsgCursor,
			Busy:           busy,
			Deliverable:    true,
		})
		lag, behind := domain.EvaluateMessageNotReceived(domain.MessageNotReceivedInput{
			LastSeenAt:   c.LastSeenAt,
			LaggingSince: &c.LaggingSince,
			Level:        level,
			LastBusyAt:   p.LastBusyAt,
		}, now, domain.DefaultNotReceivedMaxOnlineAge, domain.DefaultNotReceivedMinLag)
		if !behind {
			continue
		}
		code := strings.TrimSpace(c.Code)
		if code == "" {
			code = fmt.Sprintf("session-%d", c.SessionID)
		}
		details, _ := json.Marshal(messageNotReceivedDetails{
			Reason:           domain.StuckReasonMessageNotReceived,
			SessionID:        c.SessionID,
			ThreadID:         c.ThreadID,
			LaggingMessageID: c.LaggingMessageID,
			ReceivedUpto:     c.ReceivedUpto,
			LagSeconds:       int(lag.Seconds()),
			MinLagSeconds:    int(domain.DefaultNotReceivedMinLag.Seconds()),
		})
		msg := fmt.Sprintf(
			"Session %s (%s@%s) has not received message %d in thread %d for %s while its machine appears online",
			code, c.AgentName, c.MachineName, c.LaggingMessageID, c.ThreadID, lag.Truncate(time.Second),
		)
		fired, err := d.recordStuckAlert(ctx, now, code, c.AgentName, c.MachineName,
			domain.InferSessionTool(c.Adapter, c.AgentType), domain.StuckReasonMessageNotReceived, msg, details)
		if err != nil {
			return emitted, err
		}
		if fired {
			emitted++
			d.postNotReceivedAlertLineOnce(ctx, c, code, lag, now)
		}
	}
	return emitted, nil
}

// postNotReceivedAlertLineOnce posts the thread system line of a lag episode,
// guarded by the episode key (session, thread, lagging message) so a still-
// lagging session is alerted once per episode, never repeated.
func (d *StuckSessionDetector) postNotReceivedAlertLineOnce(
	ctx context.Context,
	c workerports.MessageNotReceivedCandidate,
	code string,
	lag time.Duration,
	now time.Time,
) {
	key := notReceivedEpisodeKey{sessionID: c.SessionID, threadID: c.ThreadID, messageID: c.LaggingMessageID}
	d.mu.Lock()
	if _, seen := d.notReceivedLines[key]; seen {
		d.mu.Unlock()
		return
	}
	d.notReceivedLines[key] = now
	d.mu.Unlock()

	body := fmt.Sprintf(
		"Session %s (%s@%s) has not received message %d in this thread for %s while its machine appears online; check the connector on that machine.",
		code, c.AgentName, c.MachineName, c.LaggingMessageID, lag.Truncate(time.Minute),
	)
	if _, err := d.workerRepo.PostMessageNotReceivedAlertLine(ctx, c.ThreadID, c.SessionID, body, now); err != nil {
		d.logger.Warn("post message not received alert line failed",
			slog.Int64("session_id", c.SessionID),
			slog.Int64("thread_id", c.ThreadID),
			slog.String("error", err.Error()),
		)
	}
}
