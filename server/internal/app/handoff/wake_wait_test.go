package handoff

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
	"odea/shared/apiv3"
)

func (r *hibernateWakeTestRepo) RecordHibernatedWakeWait(_ context.Context, handoffID int64, cause domain.WakeWaitCause, threadID int64, now time.Time) (bool, error) {
	for sid, item := range r.handoffs {
		if item.ID != handoffID || item.State != domain.HandoffStateHibernated {
			continue
		}
		if item.WakeWaitCause == cause {
			return false, nil
		}
		item.WakeWaitCause = cause
		if item.WakeWaitingSince == nil {
			stamp := now
			item.WakeWaitingSince = &stamp
		}
		if threadID > 0 {
			tid := threadID
			item.WakeThreadID = &tid
		}
		r.handoffs[sid] = item
		return true, nil
	}
	return false, nil
}

func (r *hibernateWakeTestRepo) ClearHibernatedWakeWait(_ context.Context, handoffID int64) error {
	for sid, item := range r.handoffs {
		if item.ID == handoffID {
			item.WakeWaitCause = ""
			item.WakeWaitingSince = nil
			item.WakeThreadID = nil
			r.handoffs[sid] = item
		}
	}
	return nil
}

func (r *hibernateWakeTestRepo) ListWaitingHibernatedHandoffs(_ context.Context, ownerUserID int64) ([]handoffports.WaitingHibernatedHandoff, error) {
	type orderedWait struct {
		item  handoffports.WaitingHibernatedHandoff
		since *time.Time
	}
	var ordered []orderedWait
	for _, item := range r.handoffs {
		if item.State != domain.HandoffStateHibernated || item.WakeWaitCause == "" {
			continue
		}
		if ownerUserID > 0 && item.OwnerUserID != nil && *item.OwnerUserID != ownerUserID {
			continue
		}
		var tid int64
		if item.WakeThreadID != nil {
			tid = *item.WakeThreadID
		}
		ordered = append(ordered, orderedWait{
			item: handoffports.WaitingHibernatedHandoff{
				HandoffID:    item.ID,
				SessionID:    item.SessionID,
				WakeThreadID: tid,
				Cause:        item.WakeWaitCause,
			},
			since: item.WakeWaitingSince,
		})
	}
	slices.SortFunc(ordered, func(a, b orderedWait) int {
		switch {
		case a.since == nil && b.since != nil:
			return 1
		case a.since != nil && b.since == nil:
			return -1
		case a.since != nil && b.since != nil:
			if c := a.since.Compare(*b.since); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.item.HandoffID, b.item.HandoffID)
	})
	out := make([]handoffports.WaitingHibernatedHandoff, 0, len(ordered))
	for _, entry := range ordered {
		out = append(out, entry.item)
	}
	return out, nil
}

func wakeWaitingLines(lines []recordedStageLine) []recordedStageLine {
	var out []recordedStageLine
	for _, line := range lines {
		handoffField, _ := line.eventData["handoff"].(map[string]any)
		if handoffField["stage"] == domain.HandoffLineStageWakeWaiting {
			out = append(out, line)
		}
	}
	return out
}

func TestWarmHibernateWake_OutOfCreditPostsNoticeOnceAndRetriesOnCreditReturn(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	harness.setQuotas(100.0, 100.0)
	harness.seedHibernated(t, map[string]any{
		"tool":  "claude-code",
		"model": "claude-sonnet-5-5",
		"level": "advanced",
		"depth": 1,
	})

	for attempt := 1; attempt <= 2; attempt++ {
		woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
		if woken != 0 || err == nil {
			t.Fatalf("attempt %d: woken=%d err=%v, want (0, error)", attempt, woken, err)
		}
		if cause, ok := domain.WakeWaitCauseOf(err); !ok || cause != domain.WakeWaitNoCredit {
			t.Fatalf("attempt %d: WakeWaitCauseOf(%v) = (%q, %v), want (no_credit, true)", attempt, err, cause, ok)
		}
	}

	waits := wakeWaitingLines(harness.repo.stageLines)
	if len(waits) != 1 {
		t.Fatalf("wake_waiting lines = %d, want 1 (no spam)", len(waits))
	}
	handoffField, _ := waits[0].eventData["handoff"].(map[string]any)
	if handoffField["wait_cause"] != string(domain.WakeWaitNoCredit) {
		t.Fatalf("wait_cause = %v, want %q", handoffField["wait_cause"], domain.WakeWaitNoCredit)
	}
	if stored := harness.repo.handoffs[harness.sess.ID]; stored.WakeWaitCause != domain.WakeWaitNoCredit || stored.WakeThreadID == nil || *stored.WakeThreadID != 77 {
		t.Fatalf("persisted wake wait = (cause=%q thread=%v), want (no_credit, 77)", stored.WakeWaitCause, stored.WakeThreadID)
	}

	if woken, err := harness.svc.RetryWaitingHibernatedHandoffs(harness.ctx); err != nil || woken != 0 {
		t.Fatalf("retry while saturated = (%d, %v), want (0, nil)", woken, err)
	}
	if len(wakeWaitingLines(harness.repo.stageLines)) != 1 {
		t.Fatalf("wake_waiting lines after saturated retry = %d, want 1", len(wakeWaitingLines(harness.repo.stageLines)))
	}

	harness.setQuotas(100.0, 15.0)
	woken, err := harness.svc.RetryWaitingHibernatedHandoffs(harness.ctx)
	if err != nil || woken != 1 {
		t.Fatalf("retry after credit return = (%d, %v), want (1, nil)", woken, err)
	}
	if len(harness.repo.createdActions) != 1 {
		t.Fatalf("spawn actions = %d, want 1", len(harness.repo.createdActions))
	}
	if stored := harness.repo.handoffs[harness.sess.ID]; stored.State != domain.HandoffStateLaunch || stored.WakeWaitCause != "" {
		t.Fatalf("handoff after auto-wake = (state=%q wait_cause=%q), want (launch, empty)", stored.State, stored.WakeWaitCause)
	}
}

func TestWarmHibernateWake_QuotaPausedSubscriptionsWaitAndWakeWhenPauseEnds(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	pauseUntil := harness.now.Add(15 * time.Minute)
	harness.repo.quotas = nil
	for idx := range harness.repo.toolAccounts {
		harness.repo.toolAccounts[idx].BillingTier = domain.BillingTierFree
		harness.repo.toolAccounts[idx].Capabilities = domain.WriteAccountBackoff(nil, "", &domain.AccountBackoff{
			N: 1, Until: pauseUntil, Reason: "rate limited",
		})
	}
	harness.seedHibernated(t, map[string]any{
		"tool":  "claude-code",
		"model": "claude-sonnet-5-5",
		"level": "advanced",
		"depth": 1,
	})

	woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
	if woken != 0 || err == nil {
		t.Fatalf("wake while quota paused = (%d, %v), want (0, error)", woken, err)
	}
	if cause, ok := domain.WakeWaitCauseOf(err); !ok || cause != domain.WakeWaitNoCredit {
		t.Fatalf("WakeWaitCauseOf(%v) = (%q, %v), want (no_credit, true)", err, cause, ok)
	}
	if len(wakeWaitingLines(harness.repo.stageLines)) != 1 {
		t.Fatalf("wake_waiting lines = %d, want 1", len(wakeWaitingLines(harness.repo.stageLines)))
	}

	harness.repo.toolAccounts[1].Capabilities = nil
	woken, err = harness.svc.RetryWaitingHibernatedHandoffsForOwner(harness.ctx, 1)
	if err != nil || woken != 1 {
		t.Fatalf("retry after pause lifted = (%d, %v), want (1, nil)", woken, err)
	}
	if len(harness.repo.createdActions) != 1 {
		t.Fatalf("spawn actions = %d, want 1", len(harness.repo.createdActions))
	}
}

func TestWarmHibernateWake_SeatLevelsForbidFreeFallbackWaitsAndWakesAutomatically(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-opus-5-5", "high")
	harness.svc.gestures = seatRule{domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}}
	harness.repo.installations[0].Capabilities = []byte(`{"state":"confirmed","models":["claude-opus-5-6"]}`)
	harness.repo.installations[1].Capabilities = []byte(`{"state":"confirmed","models":["gemini-4-hydrogen-medium"]}`)
	harness.repo.toolAccounts[1].BillingTier = domain.BillingTierFree
	harness.setQuotas(100.0, 5.0)
	harness.seedHibernated(t, map[string]any{
		"tool":      "claude-code",
		"model":     "claude-opus-5-5",
		"reasoning": "high",
		"level":     "expert",
		"depth":     1,
	})

	for range 2 {
		woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
		if woken != 0 || err == nil {
			t.Fatalf("wake blocked by seat levels = (%d, %v), want (0, error)", woken, err)
		}
		if cause, ok := domain.WakeWaitCauseOf(err); !ok || cause != domain.WakeWaitSeatLevels {
			t.Fatalf("WakeWaitCauseOf(%v) = (%q, %v), want (seat_levels, true)", err, cause, ok)
		}
	}

	waits := wakeWaitingLines(harness.repo.stageLines)
	if len(waits) != 1 {
		t.Fatalf("wake_waiting lines = %d, want 1 (no spam)", len(waits))
	}
	handoffField, _ := waits[0].eventData["handoff"].(map[string]any)
	if handoffField["wait_cause"] != string(domain.WakeWaitSeatLevels) {
		t.Fatalf("wait_cause = %v, want %q", handoffField["wait_cause"], domain.WakeWaitSeatLevels)
	}
	if len(harness.repo.createdActions) != 0 {
		t.Fatalf("must not launch a forbidden model outside seat levels, got %d actions", len(harness.repo.createdActions))
	}

	harness.setQuotas(20.0, 5.0)
	woken, err := harness.svc.RetryWaitingHibernatedHandoffs(harness.ctx)
	if err != nil || woken != 1 {
		t.Fatalf("retry after expert credit return = (%d, %v), want (1, nil)", woken, err)
	}
	spawn := harness.lastSpawnParams(t)
	if spawn["tool"] != "claude-code" || spawn["level"] != "expert" {
		t.Fatalf("spawned tool=%v level=%v, want claude-code / expert", spawn["tool"], spawn["level"])
	}
}

func TestWarmHibernateWake_NonCreditRefusalsNeverWaitOrPostNotice(t *testing.T) {
	t.Run("manual only accounts", func(t *testing.T) {
		harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
		for i := range harness.repo.toolAccounts {
			harness.repo.toolAccounts[i].ManualOnly = true
		}
		harness.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5", "level": "advanced"})
		woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
		if woken != 0 || err == nil {
			t.Fatalf("woken=%d err=%v, want (0, error)", woken, err)
		}
		if len(wakeWaitingLines(harness.repo.stageLines)) != 0 || harness.repo.handoffs[harness.sess.ID].WakeWaitCause != "" {
			t.Fatalf("manual-only refusal must not record wake wait or post notice: lines=%d cause=%q",
				len(wakeWaitingLines(harness.repo.stageLines)), harness.repo.handoffs[harness.sess.ID].WakeWaitCause)
		}
	})

	t.Run("suspended accounts", func(t *testing.T) {
		harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
		for i := range harness.repo.toolAccounts {
			harness.repo.toolAccounts[i].Suspended = true
		}
		harness.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5", "level": "advanced"})
		woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
		if woken != 0 || err == nil {
			t.Fatalf("woken=%d err=%v, want (0, error)", woken, err)
		}
		if len(wakeWaitingLines(harness.repo.stageLines)) != 0 || harness.repo.handoffs[harness.sess.ID].WakeWaitCause != "" {
			t.Fatalf("suspended refusal must not record wake wait or post notice: lines=%d cause=%q",
				len(wakeWaitingLines(harness.repo.stageLines)), harness.repo.handoffs[harness.sess.ID].WakeWaitCause)
		}
	})

	t.Run("explicit API key exhausted waits then wakes, auth failure does not", func(t *testing.T) {
		harness := newWakeTestHarness(t, "gemini-2.5-pro", "")
		apiAccID := int64(101)
		harness.sess.Adapter, harness.sess.AgentType, harness.sess.ToolAccountID = "pi", "pi", &apiAccID
		harness.sessions.sessions[harness.sess.ID] = harness.sess
		harness.repo.installations = []domain.Installation{{
			ID: 1, MachineID: 10, MachineName: "devbox", Tool: "pi",
			Capabilities: []byte(`{"parallel_accounts":"yes","models":["gemini-2.5-pro"]}`),
			Accounts:     []domain.InstallationAccount{{InstallationID: 1, ToolAccountID: apiAccID, Provider: "google", Models: json.RawMessage(`["gemini-2.5-pro"]`)}},
		}}
		harness.repo.toolAccounts = []domain.ToolAccount{{
			ID: apiAccID, OwnerUserID: 1, Provider: "google", Label: "Google API",
			Type: domain.AccountTypeAPI, Key: "google:api:fp-1", ManualOnly: true,
		}}
		full := 100.0
		resets := harness.now.Add(time.Hour)
		harness.repo.quotas = []domain.QuotaWindow{{ToolAccountID: apiAccID, WindowName: "5h", Utilization: &full, MeasuredAt: harness.now, ResetsAt: &resets}}
		harness.seedHibernated(t, map[string]any{"tool": "pi", "model": "gemini-2.5-pro", "level": "standard"})

		_, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
		if cause, ok := domain.WakeWaitCauseOf(err); !ok || cause != domain.WakeWaitNoCredit {
			t.Fatalf("exhausted API key: WakeWaitCauseOf(%v) = (%q, %v), want (no_credit, true)", err, cause, ok)
		}
		if len(wakeWaitingLines(harness.repo.stageLines)) != 1 {
			t.Fatalf("wake_waiting lines = %d, want 1", len(wakeWaitingLines(harness.repo.stageLines)))
		}

		harness.repo.toolAccounts[0].Capabilities = []byte(`{"machines":{"devbox":{"key":"google:api:fp-1","state":"confirmed","error":"missing key","error_code":"auth_failed"}}}`)
		if woken, err := harness.svc.RetryWaitingHibernatedHandoffs(harness.ctx); err != nil || woken != 0 {
			t.Fatalf("retry on auth_failed = (%d, %v), want (0, nil)", woken, err)
		}
		if got := harness.repo.handoffs[harness.sess.ID].WakeWaitCause; got != "" {
			t.Fatalf("wait cause after non-credit refusal = %q, want cleared", got)
		}
	})
}

func TestRetryWaitingHibernatedHandoffs_ClearsWaitWhenNoOpenThreadRemains(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	harness.setQuotas(100.0, 100.0)
	harness.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5", "level": "advanced"})
	if _, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil); err == nil {
		t.Fatal("expected wake to wait on credit")
	}
	stored := harness.repo.handoffs[harness.sess.ID]
	stored.WakeThreadID = nil
	harness.repo.handoffs[harness.sess.ID] = stored

	harness.setQuotas(10.0, 10.0)
	if woken, err := harness.svc.RetryWaitingHibernatedHandoffs(harness.ctx); err != nil || woken != 0 {
		t.Fatalf("retry with no open thread = (%d, %v), want (0, nil)", woken, err)
	}
	if len(harness.repo.createdActions) != 0 || harness.repo.handoffs[harness.sess.ID].WakeWaitCause != "" {
		t.Fatalf("expected no launch and cleared wait, actions=%d cause=%q",
			len(harness.repo.createdActions), harness.repo.handoffs[harness.sess.ID].WakeWaitCause)
	}
}

func TestWakeHibernated_DoesNotLeakIntoReadRetryList(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	harness.setQuotas(100.0, 100.0)
	harness.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5", "level": "advanced"})

	_, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if len(pendingRetries(harness.svc)) != 0 {
		t.Fatalf("credit wake wait must not enter the 1h read-retry list: got %d", len(pendingRetries(harness.svc)))
	}
}

func TestRetryWaitingHibernatedHandoffs_ClearsWaitWhenMutedQuietDuringWait(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	harness.setQuotas(100.0, 100.0)
	handoffID := harness.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5", "level": "advanced"})

	if _, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil); err == nil {
		t.Fatal("expected wake to wait on credit")
	}
	harness.repo.sleeping = map[int64]domain.SleepingParticipation{handoffID: domain.SleepingParticipationQuiet}
	harness.setQuotas(10.0, 10.0)

	woken, err := harness.svc.RetryWaitingHibernatedHandoffs(harness.ctx)
	if err != nil || woken != 0 {
		t.Fatalf("retry while muted quiet = (%d, %v), want (0, nil)", woken, err)
	}
	if len(harness.repo.createdActions) != 0 || harness.repo.handoffs[harness.sess.ID].WakeWaitCause != "" {
		t.Fatalf("quiet agent must not wake and wait must clear: actions=%d cause=%q",
			len(harness.repo.createdActions), harness.repo.handoffs[harness.sess.ID].WakeWaitCause)
	}
}

func TestRetryWaitingHibernatedHandoffs_BoundsBatchPerPass(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	harness.setQuotas(10.0, 10.0)
	raw, err := json.Marshal(map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5", "level": "advanced", "depth": 1})
	if err != nil {
		t.Fatal(err)
	}
	const total = DefaultWakeWaitRetryBatchLimit + 1
	threadID := int64(77)
	for idx := range total {
		sid := int64(700 + idx)
		sess := harness.sess
		sess.ID, sess.AgentID, sess.Code = sid, sid+10, fmt.Sprintf("s%d", sid)
		harness.sessions.sessions[sid] = sess
		stamp := harness.now.Add(time.Duration(idx) * time.Second)
		harness.repo.handoffs[sid] = domain.Handoff{
			ID: int64(950 + idx), SessionID: sid, AgentID: sess.AgentID,
			State: domain.HandoffStateHibernated, RequesterKind: domain.RequesterKindOperator,
			RequesterHandle: "owner@odea", Parameters: raw, HandoffNote: "Resume cleanly.",
			Reason: "warm hibernate", TriggerKind: domain.HandoffTriggerHibernate,
			WakeWaitCause: domain.WakeWaitNoCredit, WakeWaitingSince: &stamp, WakeThreadID: &threadID,
		}
	}

	first, err := harness.svc.RetryWaitingHibernatedHandoffs(harness.ctx)
	if err != nil || first != DefaultWakeWaitRetryBatchLimit {
		t.Fatalf("first retry batch = (%d, %v), want (%d, nil)", first, err, DefaultWakeWaitRetryBatchLimit)
	}
	second, err := harness.svc.RetryWaitingHibernatedHandoffs(harness.ctx)
	if err != nil || second != 1 {
		t.Fatalf("second retry batch = (%d, %v), want (1, nil)", second, err)
	}
}

func TestRetryWaitingHibernatedHandoffs_BlockedWaitsDoNotStarveLaterWakeableWait(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	apiAccID := int64(101)
	harness.repo.installations[0].Capabilities = []byte(`{"state":"confirmed","models":["claude-sonnet-5-5"]}`)
	harness.repo.installations = append(harness.repo.installations, domain.Installation{
		ID: 3, MachineID: 10, MachineName: "devbox", Tool: "pi",
		Capabilities: []byte(`{"state":"confirmed","parallel_accounts":"yes","models":["gemini-2.5-pro"]}`),
		Accounts:     []domain.InstallationAccount{{InstallationID: 3, ToolAccountID: apiAccID, Provider: "google", Models: json.RawMessage(`["gemini-2.5-pro"]`)}},
	})
	harness.repo.toolAccounts = append(harness.repo.toolAccounts, domain.ToolAccount{
		ID: apiAccID, OwnerUserID: 1, Provider: "google", Label: "Google API",
		Type: domain.AccountTypeAPI, Key: "google:api:fp-1", ManualOnly: true,
	})
	harness.setQuotas(10.0, 10.0)
	full := 100.0
	resets := harness.now.Add(time.Hour)
	harness.repo.quotas = append(harness.repo.quotas, domain.QuotaWindow{
		ToolAccountID: apiAccID, WindowName: "5h", Utilization: &full, MeasuredAt: harness.now, ResetsAt: &resets,
	})

	blockedRaw, err := json.Marshal(map[string]any{"tool": "pi", "model": "gemini-2.5-pro", "level": "standard", "depth": 1})
	if err != nil {
		t.Fatal(err)
	}
	wakeableRaw, err := json.Marshal(map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5", "level": "advanced", "depth": 1})
	if err != nil {
		t.Fatal(err)
	}

	threadID := int64(77)
	for idx := range DefaultWakeWaitRetryBatchLimit {
		sid := int64(800 + idx)
		sess := harness.sess
		sess.ID, sess.AgentID, sess.Code = sid, sid+10, fmt.Sprintf("b%d", sid)
		sess.Adapter, sess.AgentType, sess.ToolAccountID = "pi", "pi", &apiAccID
		harness.sessions.sessions[sid] = sess
		stamp := harness.now.Add(time.Duration(idx) * time.Second)
		harness.repo.handoffs[sid] = domain.Handoff{
			ID: int64(960 + idx), SessionID: sid, AgentID: sess.AgentID,
			State: domain.HandoffStateHibernated, RequesterKind: domain.RequesterKindOperator,
			RequesterHandle: "owner@odea", Parameters: blockedRaw, HandoffNote: "Still waiting on API key.",
			Reason: "warm hibernate", TriggerKind: domain.HandoffTriggerHibernate,
			WakeWaitCause: domain.WakeWaitNoCredit, WakeWaitingSince: &stamp, WakeThreadID: &threadID,
		}
	}

	wakeableSID := int64(800 + DefaultWakeWaitRetryBatchLimit)
	wakeableSess := harness.sess
	wakeableSess.ID, wakeableSess.AgentID, wakeableSess.Code = wakeableSID, wakeableSID+10, "w999"
	harness.sessions.sessions[wakeableSID] = wakeableSess
	wakeableStamp := harness.now.Add(time.Duration(DefaultWakeWaitRetryBatchLimit) * time.Second)
	harness.repo.handoffs[wakeableSID] = domain.Handoff{
		ID: int64(960 + DefaultWakeWaitRetryBatchLimit), SessionID: wakeableSID, AgentID: wakeableSess.AgentID,
		State: domain.HandoffStateHibernated, RequesterKind: domain.RequesterKindOperator,
		RequesterHandle: "owner@odea", Parameters: wakeableRaw, HandoffNote: "Ready to resume.",
		Reason: "warm hibernate", TriggerKind: domain.HandoffTriggerHibernate,
		WakeWaitCause: domain.WakeWaitNoCredit, WakeWaitingSince: &wakeableStamp, WakeThreadID: &threadID,
	}

	woken, err := harness.svc.RetryWaitingHibernatedHandoffs(harness.ctx)
	if err != nil || woken != 1 {
		t.Fatalf("first retry pass with %d blocked waits ahead = (%d, %v), want (1, nil)", DefaultWakeWaitRetryBatchLimit, woken, err)
	}
	if got := harness.repo.handoffs[wakeableSID]; got.State != domain.HandoffStateLaunch || got.WakeWaitCause != "" {
		t.Fatalf("4th wakeable handoff = (state=%q cause=%q), want (launch, empty)", got.State, got.WakeWaitCause)
	}
	for idx := range DefaultWakeWaitRetryBatchLimit {
		sid := int64(800 + idx)
		if got := harness.repo.handoffs[sid]; got.State != domain.HandoffStateHibernated || got.WakeWaitCause != domain.WakeWaitNoCredit {
			t.Fatalf("blocked handoff %d = (state=%q cause=%q), want (hibernated, no_credit)", idx, got.State, got.WakeWaitCause)
		}
	}
}

func TestWakeHibernated_DepartBelowMaxChecksRepoApprovalOnFinalTool(t *testing.T) {
	setupScenario := func(t *testing.T, claudeNeedsApproval, geminiNeedsApproval bool) *wakeTestHarness {
		t.Helper()
		harness := newWakeTestHarness(t, "gemini-4-hydrogen-medium", "")
		harness.sess.Adapter, harness.sess.AgentType = "gemini", "gemini"
		harness.sess.CWD, harness.sess.Repo = "/work/acme", "acme"
		harness.sessions.sessions[harness.sess.ID] = harness.sess
		repoJSON := func(toApprove bool) string {
			if toApprove {
				return `{"name":"acme","path":"/work/acme","to_approve":true}`
			}
			return `{"name":"acme","path":"/work/acme"}`
		}
		harness.repo.installations[0].Capabilities = []byte(`{"state":"confirmed","models":["claude-fable-5-2"],"repositories":[` + repoJSON(claudeNeedsApproval) + `]}`)
		harness.repo.installations[1].Capabilities = []byte(`{"state":"confirmed","models":["gemini-4-hydrogen-medium"],"repositories":[` + repoJSON(geminiNeedsApproval) + `]}`)
		harness.repo.choices = []domain.InventoryChoice{
			{MachineID: 10, Kind: "root", Key: "/work", State: domain.ChoiceStateConfirmed},
			{MachineID: 10, Kind: "trusted_root", Key: "/work", State: domain.ChoiceStateConfirmed},
		}
		harness.setQuotas(10.0, 20.0)
		harness.seedHibernated(t, map[string]any{
			"tool":  "gemini",
			"model": "gemini-4-hydrogen-medium",
			"level": "max",
			"depth": 1,
		})
		return harness
	}

	t.Run("unapproved initial max tool does not block approved final tool", func(t *testing.T) {
		harness := setupScenario(t, true, false)
		woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
		if err != nil || woken != 1 {
			t.Fatalf("wake = (%d, %v), want (1, nil) on approved final tool gemini", woken, err)
		}
		if tool := harness.lastSpawnParams(t)["tool"]; tool != "gemini" {
			t.Fatalf("spawned tool = %v, want gemini", tool)
		}
	})

	t.Run("approved initial max tool still refuses unapproved final tool", func(t *testing.T) {
		harness := setupScenario(t, false, true)
		woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
		if woken != 0 || err == nil {
			t.Fatalf("wake = (%d, %v), want refusal on unapproved final tool gemini", woken, err)
		}
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeRepositoryNeedsApproval {
			t.Fatalf("err = %v, want refusal %q", err, apiv3.CodeRepositoryNeedsApproval)
		}
		if len(harness.repo.createdActions) != 0 {
			t.Fatalf("spawn actions = %d, want 0", len(harness.repo.createdActions))
		}
	})
}
