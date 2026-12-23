package worker

// Worker credit alerts and reset wake-up claims.

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

type creditAlertKey struct {
	SessionID int64
	ThreadID  int64
	Provider  string
	ResetKey  string
}

type creditResetWakeKey struct {
	OwnerID   int64
	MachineID int64
	Provider  string
	ResetKey  string
}

// postCreditAlert tells the threads where a message awaits the session that its
// subscription is exhausted or suspended, once each time in each thread.
func (s *Service) postCreditAlert(
	ctx context.Context,
	c creditBlockedSession,
	heldThreadIDs []int64,
	now time.Time,
) (int, []pendingThreadEvent) {
	sess, provider, suspendedAt := c.sess, c.provider, c.suspendedAt
	content, evData, resetKey, threadIDs, evErr := creditAlertContent(c, heldThreadIDs, now)
	if evErr != nil {
		s.logger.Warn("credit alert not written", slog.Int64("session_id", sess.SessionID), slog.String("provider", provider), slog.String("error", evErr.Error()))
		return 0, nil
	}
	var (
		posted int
		events []pendingThreadEvent
	)
	for _, tid := range threadIDs {
		if suspendedAt == nil {
			// Best-effort on purpose: unread, the claim below still deduplicates.
			if s.stores.CreditArbitration != nil {
				if already, err := s.stores.CreditArbitration.CreditPauseNoticeAlreadyPosted(ctx, tid, provider, resetKey); err == nil && already {
					continue
				}
			}
			// Deduplicate once per (thread_id, provider, reset_cycle).
			if !s.claimCreditAlertSlot(ctx, 0, tid, provider, resetKey, now) {
				continue
			}
		} else {
			if !s.claimCreditAlertSlot(ctx, sess.SessionID, tid, provider, resetKey, now) {
				continue
			}
		}
		var (
			msgID    int64
			inserted bool
		)
		err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			var txErr error
			msgID, inserted, txErr = s.stores.ThreadOutputs.InsertSystemMessage(txCtx, tid, content, "invited", evData, &sess.AgentID, &sess.SessionID, now)
			return txErr
		})
		if err != nil {
			s.logger.Warn("credit alert not written", slog.Int64("session_id", sess.SessionID), slog.Int64("thread_id", tid), slog.String("error", err.Error()))
			continue
		}
		if !inserted {
			continue
		}
		posted++
		events = append(events, pendingThreadEvent{
			ThreadID: tid,
			Event: domain.LiveCreditExhausted{
				MessageID: msgID,
				Provider:  provider,
				SessionID: sess.SessionID,
				ThreadID:  tid,
			},
		})
	}
	return posted, events
}

// creditAlertContent builds the alert line, event data, dedupe reset key and
// target threads for a credit alert.
func creditAlertContent(c creditBlockedSession, heldThreadIDs []int64, now time.Time) (string, []byte, string, []int64, error) {
	sess, provider, window, suspendedAt, project := c.sess, c.provider, c.window, c.suspendedAt, c.project
	label := fmt.Sprintf("%s@%s#%s", sess.AgentName, sess.MachineName, sess.Code)
	detail := &domain.CreditExhaustedDetail{Provider: provider, Session: label}
	var resetKey, content string
	threadIDs := sess.WaitingThreadIDs
	if len(threadIDs) == 0 {
		threadIDs = creditLineThreads(sess)
	}
	if suspendedAt != nil {
		resetKey = "suspended:" + suspendedAt.UTC().Format(time.RFC3339)
		content = fmt.Sprintf("Subscription suspended: messages for %s wait (%s).", label, provider)
		if sess.WaitingSince == nil {
			content = fmt.Sprintf("Subscription suspended: %s stays on %s, no other subscription takes it.", label, provider)
		}
		detail.Suspended = true
		threadIDs = heldThreadIDs
	} else {
		resetKey = now.UTC().Format("2006-01-02")
		if window.ResetsAt != nil {
			// Providers report the same reset a few instants apart from one measure to the next.
			resetKey = window.ResetsAt.UTC().Round(time.Hour).Format(time.RFC3339)
			detail.ResetsAt = window.ResetsAt.UTC().Format(time.RFC3339)
		}
		detail.ResetCycle = resetKey
		detail.Paused = true
		util := domain.WallThreshold
		if window.Utilization != nil {
			util = *window.Utilization
		}
		if c.cause == domain.UnavailableCauseTurnCut {
			content = fmt.Sprintf("Usage limit reached for %s (%s): its last turn was cut, no other subscription takes it for now.", label, provider)
		} else if window.ResetsAt != nil {
			content = fmt.Sprintf(
				"Credit paused for %s (%s %s at %.0f%%): context kept, expected resume at %s.",
				label, provider, window.WindowName, util, window.ResetsAt.UTC().Format("15:04 UTC"),
			)
		} else {
			content = fmt.Sprintf(
				"Credit paused for %s (%s %s at %.0f%%): context kept, will resume automatically when credit returns.",
				label, provider, window.WindowName, util,
			)
		}
		detail.Window = window.WindowName
		detail.Utilization = util
	}
	if project.ClientZDR {
		content += " " + domain.ClientZDRWaits
		detail.ClientZDR = true
	}
	_, evData, err := domain.EncodeEventFields(domain.InvitedEvent{Cause: domain.InviteCauseCreditExhausted, Credit: detail})
	return content, evData, resetKey, threadIDs, err
}

func creditAlertEphemeralKey(sessionID, threadID int64, provider, resetKey string) string {
	return fmt.Sprintf("credit_alert:%d:%d:%s:%s", sessionID, threadID, provider, resetKey)
}

// The cache reads of the claims are best-effort: when the store fails, the
// in-memory map below deduplicates. Nothing is launched or switched on them.
func (s *Service) claimCreditAlertSlot(ctx context.Context, sessionID, threadID int64, provider, resetKey string, now time.Time) bool {
	if s.ephemeral != nil {
		ekey := creditAlertEphemeralKey(sessionID, threadID, provider, resetKey)
		if _, found, err := s.ephemeral.GetKV(ctx, ekey); err == nil {
			if found {
				return false
			}
			if err := s.ephemeral.SetKV(ctx, ekey, []byte("1"), creditAlertTTL); err == nil {
				return true
			}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	cutoff := now.Add(-creditAlertTTL)
	for k, ts := range s.creditAlertsSent {
		if !ts.After(cutoff) {
			delete(s.creditAlertsSent, k)
		}
	}
	key := creditAlertKey{SessionID: sessionID, ThreadID: threadID, Provider: provider, ResetKey: resetKey}
	if _, exists := s.creditAlertsSent[key]; exists {
		return false
	}
	if len(s.creditAlertsSent) >= creditAlertCap {
		for k := range s.creditAlertsSent {
			delete(s.creditAlertsSent, k)
			if len(s.creditAlertsSent) < creditAlertCap {
				break
			}
		}
	}
	s.creditAlertsSent[key] = now
	return true
}

func (s *Service) claimCreditResetWakeSlot(ctx context.Context, ownerID, machineID int64, provider, resetKey string, now time.Time) bool {
	ttl := 2 * domain.CreditMeasureMaxAge
	if s.ephemeral != nil {
		ekey := fmt.Sprintf("credit_reset_wake:%d:%d:%s:%s", ownerID, machineID, provider, resetKey)
		if _, found, err := s.ephemeral.GetKV(ctx, ekey); err == nil {
			if found {
				return false
			}
			if err := s.ephemeral.SetKV(ctx, ekey, []byte("1"), ttl); err == nil {
				return true
			}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.creditResetWakesSent == nil {
		s.creditResetWakesSent = make(map[creditResetWakeKey]time.Time)
	}
	cutoff := now.Add(-ttl)
	for k, ts := range s.creditResetWakesSent {
		if !ts.After(cutoff) {
			delete(s.creditResetWakesSent, k)
		}
	}
	key := creditResetWakeKey{OwnerID: ownerID, MachineID: machineID, Provider: provider, ResetKey: resetKey}
	if _, exists := s.creditResetWakesSent[key]; exists {
		return false
	}
	if len(s.creditResetWakesSent) >= creditAlertCap {
		for k := range s.creditResetWakesSent {
			delete(s.creditResetWakesSent, k)
			if len(s.creditResetWakesSent) < creditAlertCap {
				break
			}
		}
	}
	s.creditResetWakesSent[key] = now
	return true
}

// creditFailoverInputs holds the inputs loaded for one owner's credit
// failover evaluation. A nil result with a nil error means there is nothing
// to evaluate for this owner.
type creditFailoverInputs struct {
	accounts      []domain.ToolAccount
	quotas        []domain.QuotaWindow
	board         domain.CreditBoard
	sessions      []workerports.CreditSession
	heldMessages  map[int64]workerports.HeldMessages
	autoSwitch    bool
	installations []domain.Installation
	choices       []domain.LevelModelChoice
	overrides     []domain.UserLevelOverride
	presences     map[int64]ports.SessionPresence
}

// sessionCredit names the tool a session runs and the account, or the provider,
// its credit is judged on.
func (in *creditFailoverInputs) sessionCredit(sess workerports.CreditSession) (string, domain.SessionCreditAccount) {
	tool := domain.InferSessionTool(sess.Adapter, sess.AgentType)
	facts := domain.CreditSession{
		ToolAccountID:  sess.ToolAccountID,
		InstallationID: sess.InstallationID,
		MachineID:      sess.MachineID,
		Tool:           tool,
		Model:          sess.Model,
	}
	provider := domain.SessionCreditProvider(facts, in.installations, in.accounts)
	return tool, domain.ResolveSessionCreditAccount(facts, provider, in.installations, in.accounts)
}

// loadCreditFailoverInputs loads accounts, quotas, sessions and related
// credit state for one owner, in evaluation order.
func (s *Service) loadCreditFailoverInputs(ctx context.Context, ownerID int64, now time.Time) (*creditFailoverInputs, error) {
	accounts, err := s.stores.CreditRead.ListOwnerToolAccounts(ctx, ownerID)
	if err != nil || len(accounts) == 0 {
		return nil, err
	}
	quotas, err := s.stores.CreditRead.ListOwnerQuotas(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	quotas = append(quotas, domain.BackoffQuotaWindows(accounts, now)...)
	launchOutcomes, err := s.stores.CreditRead.ListRecentProviderLaunchOutcomes(ctx, ownerID, now.Add(-domain.LaunchFailureWindow))
	if err != nil {
		return nil, err
	}
	board := domain.NewCreditBoard(accounts, quotas, launchOutcomes, now)
	if board.Quiet() {
		return nil, nil
	}
	sessions, err := s.stores.CreditRead.ListOpenCreditSessions(ctx, ownerID, now.Add(-domain.ChainAliveMaxAge))
	if err != nil || len(sessions) == 0 {
		return nil, err
	}
	heldMessages, err := s.loadCreditHeldMessages(ctx, ownerID, board, now)
	if err != nil {
		return nil, err
	}
	autoSwitch, err := s.stores.CreditOwnerConfig.GetOwnerAutoSwitchOnUnavailable(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	installations, err := s.stores.CreditOwnerConfig.ListOwnerInstallations(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	overrides, err := s.stores.CreditOwnerConfig.ListUserLevelOverrides(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	choices, err := s.stores.CreditOwnerConfig.ListUserLevelModelChoices(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return &creditFailoverInputs{
		accounts:      accounts,
		quotas:        quotas,
		board:         board,
		sessions:      sessions,
		heldMessages:  heldMessages,
		autoSwitch:    autoSwitch,
		installations: installations,
		choices:       choices,
		overrides:     overrides,
		presences:     s.creditSessionPresences(ctx, sessions),
	}, nil
}

// loadCreditHeldMessages loads held messages since the earliest suspension.
func (s *Service) loadCreditHeldMessages(ctx context.Context, ownerID int64, board domain.CreditBoard, now time.Time) (map[int64]workerports.HeldMessages, error) {
	since := board.EarliestSuspension()
	if since == nil {
		return nil, nil
	}
	if since.After(now) {
		since = &now
	}
	return s.stores.CreditRead.ListHeldMessages(ctx, ownerID, *since)
}

// creditSessionPresences fetches ephemeral presence for all open sessions.
func (s *Service) creditSessionPresences(ctx context.Context, sessions []workerports.CreditSession) map[int64]ports.SessionPresence {
	presences := make(map[int64]ports.SessionPresence)
	if s.ephemeral == nil {
		return presences
	}
	ids := make([]int64, 0, len(sessions))
	for _, sess := range sessions {
		ids = append(ids, sess.SessionID)
	}
	if pm, err := s.ephemeral.GetPresences(ctx, ids); err == nil {
		presences = pm
	}
	return presences
}

// wakeCreditResetMachines wakes machines whose credit-paused sessions had an
// exhausted window pass resets_at + CreditResetWakeDelay and are unblocked.
func (s *Service) wakeCreditResetMachines(ctx context.Context, ownerID int64, inputs *creditFailoverInputs, now time.Time) (int, []pendingMachineEvent) {
	effects := 0
	var machineEvents []pendingMachineEvent
	wokenMachines := make(map[int64]bool)
	for _, sess := range inputs.sessions {
		if wokenMachines[sess.MachineID] {
			continue
		}
		tool, account := inputs.sessionCredit(sess)
		prov := account.Provider
		if prov == "" {
			continue
		}
		scopes := domain.ScopesForModel(tool, sess.Model, prov)
		windows := inputs.board.StateOf(account).Windows
		if domain.CreditExhausted(windows, scopes, now) != nil {
			continue
		}
		due := domain.CreditResetDueForWakeWindow(windows, scopes, now)
		if due == nil {
			continue
		}
		resetKey := due.ResetsAt.UTC().Format(time.RFC3339)
		if !s.claimCreditResetWakeSlot(ctx, ownerID, sess.MachineID, prov, resetKey, now) {
			continue
		}
		wokenMachines[sess.MachineID] = true
		effects++
		machineEvents = append(machineEvents, pendingMachineEvent{
			MachineID:    sess.MachineID,
			DeliveryOnly: true,
			Event: domain.LiveCreditResumed{
				MachineID: sess.MachineID,
				Provider:  prov,
				Reason:    "credit_reset_due",
				ResetsAt:  resetKey,
			},
		})
	}
	return effects, machineEvents
}

// buildCreditSwitchParams builds the spawn action parameters and rescue note
// for a credit switch to the target installation/model.
func (s *Service) buildCreditSwitchParams(ctx context.Context, c creditBlockedSession, targetInst *domain.Installation, target domain.AvailableModel, now time.Time) (map[string]any, string) {
	successorName := strings.TrimSpace(c.sess.Role)
	if successorName == "" {
		successorName = strings.TrimSpace(c.sess.AgentName)
	}
	if successorName == "" {
		successorName = targetInst.Tool
	}
	acceptedReasoning := ""
	if r := strings.TrimSpace(c.sess.Reasoning); r != "" && domain.ToolAcceptsReasoning(targetInst.Tool, r) {
		acceptedReasoning = r
	}
	// The effort the target model serves its level with wins over the old one.
	if target.Effort != "" {
		acceptedReasoning = target.Effort
	}
	note := s.buildRescueHandoffInstruction(ctx, c.sess, c.cause, targetInst.Tool, target.ID, acceptedReasoning, now)
	paramsMap := map[string]any{
		"machine_id":                    c.sess.MachineID,
		"predecessor_id":                c.sess.SessionID,
		"predecessor_session_id":        c.sess.SessionID,
		"tool":                          targetInst.Tool,
		"model":                         target.ID,
		"instruction":                   note,
		"role":                          c.sess.Role,
		"name":                          successorName,
		"from_provider":                 c.provider,
		"unavailable_cause":             string(c.cause),
		"rescue":                        true,
		domain.HandoffParamCreditSwitch: true,
	}
	if strings.TrimSpace(c.sess.CWD) != "" {
		paramsMap["folder"] = strings.TrimSpace(c.sess.CWD)
	} else if repoName := domain.SessionRepoName("", c.sess.Repo); repoName != "" {
		paramsMap["repository"] = repoName
	}
	if acceptedReasoning != "" {
		paramsMap["reasoning"] = acceptedReasoning
	}
	if level := creditSwitchLevel(c); level != "" {
		paramsMap["level"] = level
	}
	if c.sess.LaunchOriginThreadID != nil {
		paramsMap["thread_id"] = *c.sess.LaunchOriginThreadID
	}
	return paramsMap, note
}
