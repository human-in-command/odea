package app

import (
	"context"
	"encoding/json"
	"odea/shared/apiv3"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// SessionLaunchMeta holds the parsed launcher handle, origin thread ID, and
// raw launch parameters from a session's spawn action.
type SessionLaunchMeta struct {
	Launcher      string
	ThreadID      *int64
	ParametersRaw []byte
}

// UIUsageSnapshot aggregates the durable state required by the UI usage
// endpoint for a [since, until) range.
type UIUsageSnapshot struct {
	RepoSlots      map[string]int
	Sessions       []ports.UsageSessionRow
	SessionIDs     []int64
	Launches       map[int64]SessionLaunchMeta
	ThreadSubjects map[int64]string
	Samples        map[int64][]domain.UsageMinuteSample
	CacheMinutes   map[int64][]domain.UsageCacheMinute
	MessageCounts  map[int64]ports.SessionMessageCounts
	QuotaHistory   []domain.QuotaHistorySample
	MeasuredSince  *time.Time
	// Handoffs are the owner's handoffs requested in the window. They are only
	// meaningful when HandoffsLoaded: a failed read is unknown, not "none".
	Handoffs       []ports.HandoffUsageRow
	HandoffsLoaded bool
}

// GetUIUsageSnapshot loads repository colors, usage sessions, spawn metadata,
// origin thread subjects, minute-bucketed usage samples, non-system message
// counts, and quota_history readings using best-effort reads.
func (s *SessionService) GetUIUsageSnapshot(
	ctx context.Context,
	ownerUserID int64,
	since, until time.Time,
	win domain.UsageWindow,
) (UIUsageSnapshot, error) {
	snap := UIUsageSnapshot{
		RepoSlots:      make(map[string]int),
		Launches:       make(map[int64]SessionLaunchMeta),
		ThreadSubjects: make(map[int64]string),
		Samples:        make(map[int64][]domain.UsageMinuteSample),
		CacheMinutes:   make(map[int64][]domain.UsageCacheMinute),
		MessageCounts:  make(map[int64]ports.SessionMessageCounts),
	}

	if rc, err := s.sessions.ListOwnerRepoColors(ctx, ownerUserID); err == nil && rc != nil {
		snap.RepoSlots = rc
	}

	if rows, err := s.sessions.ListUsageSessions(ctx, ownerUserID, since, until); err == nil {
		snap.Sessions = rows
		snap.SessionIDs = make([]int64, 0, len(rows))
		for _, r := range rows {
			snap.SessionIDs = append(snap.SessionIDs, r.ID)
		}
	}

	if len(snap.SessionIDs) > 0 {
		if actions, err := s.sessions.ListSessionSpawnActions(ctx, snap.SessionIDs); err == nil {
			var tids []int64
			snap.Launches, tids = parseUsageSpawnLaunches(actions)
			if len(tids) > 0 {
				if subjs, err := s.sessions.ListThreadSubjectsByIDs(ctx, tids); err == nil && subjs != nil {
					snap.ThreadSubjects = subjs
				}
			}
		}
		if msgs, err := s.sessions.ListSessionMessageCounts(ctx, snap.SessionIDs, since, until); err == nil && msgs != nil {
			snap.MessageCounts = msgs
		}
		if samples, err := s.sessions.ListUsageMinuteSamples(ctx, snap.SessionIDs, since, until, win.Step.Seconds(), int64(win.Bars()-1)); err == nil && samples != nil {
			snap.Samples = samples
		}
		if cacheMinutes, err := s.sessions.ListUsageCacheMinutes(ctx, snap.SessionIDs, since, until); err == nil && cacheMinutes != nil {
			snap.CacheMinutes = cacheMinutes
		}
	}

	if oldest, err := s.sessions.GetOldestActivityMinute(ctx); err == nil {
		snap.MeasuredSince = oldest
	}

	if qh, err := s.sessions.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, since, until); err == nil {
		snap.QuotaHistory = qh
	}

	if hs, err := s.sessions.ListOwnerHandoffUsage(ctx, ownerUserID, since, until); err == nil {
		snap.Handoffs = hs
		snap.HandoffsLoaded = true
	}

	return snap, nil
}

// GetOldestActivityMinute returns the earliest recorded activity minute (nil when empty).
func (s *SessionService) GetOldestActivityMinute(ctx context.Context) *time.Time {
	oldest, err := s.sessions.GetOldestActivityMinute(ctx)
	if err != nil {
		return nil
	}
	return oldest
}

// GetOwnerAccountUsageSummary loads trailing 24h and 7d real observed token
// usage per tool account and provider for the Subscriptions screen and ribbon.
func (s *SessionService) GetOwnerAccountUsageSummary(
	ctx context.Context,
	ownerUserID int64,
	now time.Time,
) ports.OwnerAccountUsageSummary {
	sum, err := s.sessions.ListOwnerAccountUsageSummary(ctx, ownerUserID, now)
	if err != nil {
		return ports.OwnerAccountUsageSummary{
			ByAccount:  make(map[int64]ports.AccountUsageSummary),
			ByProvider: make(map[string]ports.AccountUsageSummary),
		}
	}
	return sum
}

func parseUsageSpawnLaunches(actions []ports.SessionSpawnActionRow) (map[int64]SessionLaunchMeta, []int64) {
	launches := make(map[int64]SessionLaunchMeta)
	tidSet := make(map[int64]struct{})
	for _, a := range actions {
		var res struct {
			SessionID int64 `json:"session_id"`
		}
		if json.Unmarshal(a.ResultRaw, &res) != nil || res.SessionID <= 0 {
			continue
		}
		launcher := a.RequesterHandle
		if idx := strings.IndexByte(launcher, '@'); idx > 0 {
			launcher = launcher[:idx]
		}
		if launcher == "" {
			launcher = "?"
		}
		launches[res.SessionID] = SessionLaunchMeta{
			Launcher:      launcher,
			ThreadID:      a.OriginThreadID,
			ParametersRaw: a.ParametersRaw,
		}
		if a.OriginThreadID != nil && *a.OriginThreadID > 0 {
			tidSet[*a.OriginThreadID] = struct{}{}
		}
	}
	if len(tidSet) == 0 {
		return launches, nil
	}
	tids := make([]int64, 0, len(tidSet))
	for tid := range tidSet {
		tids = append(tids, tid)
	}
	return launches, tids
}

// UsageSubscriptionsData is what the subscriptions block of the usage screen
// reads: the owner's accounts with their 24h and 7d activity, and the quota
// history long enough for a forecast.
type UsageSubscriptionsData struct {
	Accounts []domain.UsageAccountInput
	History  []domain.QuotaHistorySample
	// Volumes is what each paid window's account consumed over its cycle. A
	// failed read leaves it empty: the reserves are then unknown (null), the
	// rest of the block is still served.
	Volumes map[domain.QuotaSeriesKey]domain.UsageCycleVolume
}

// usageQuotaHistorySpan is the history a quota forecast learns from (a window
// longer than a week learns from more than a month).
const usageQuotaHistorySpan = 35 * 24 * time.Hour

// GetUsageSubscriptionsData loads the subscriptions inputs. Any failed read
// returns an error: unknown must not look like "no subscription".
func (s *SessionService) GetUsageSubscriptionsData(ctx context.Context, ownerUserID int64, now time.Time) (UsageSubscriptionsData, error) {
	rows, err := s.sessions.ListOwnerUsageAccounts(ctx, ownerUserID, now)
	if err != nil {
		return UsageSubscriptionsData{}, err
	}
	summary, err := s.sessions.ListOwnerAccountUsageSummary(ctx, ownerUserID, now)
	if err != nil {
		return UsageSubscriptionsData{}, err
	}
	history, err := s.sessions.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, now.Add(-usageQuotaHistorySpan), now)
	if err != nil {
		return UsageSubscriptionsData{}, err
	}
	accounts := make([]domain.UsageAccountInput, 0, len(rows))
	for _, r := range rows {
		acc := domain.ToolAccount{
			Type:                r.Type,
			BillingTier:         domain.BillingTier(r.BillingTier),
			BillingTierOverride: domain.BillingTier(r.BillingTierOverride),
		}
		in := domain.UsageAccountInput{
			ID: r.ID, Provider: r.Provider, Label: r.Label,
			Tier:            domain.EffectiveAccountBillingTier(acc),
			LastActivityAt:  r.LastActivityAt,
			ActiveSeconds7d: r.ActiveSeconds7d,
		}
		if sum, ok := summary.ByAccount[r.ID]; ok {
			in.Sessions24h, in.Sessions7d = int(sum.Last24h.Sessions), int(sum.Last7d.Sessions)
			if sum.Last24h.RequestsReported {
				v := sum.Last24h.Requests
				in.Calls24h = &v
			}
			if sum.Last7d.RequestsReported {
				v := sum.Last7d.Requests
				in.Calls7d = &v
			}
		}
		accounts = append(accounts, in)
	}
	return UsageSubscriptionsData{Accounts: accounts, History: history, Volumes: s.usageCycleVolumes(ctx, ownerUserID, accounts, history, now)}, nil
}

// UsageLineageData is the handoff chains touching a set of sessions, in the
// domain shape the usage screen builds lineages from.
type UsageLineageData struct {
	Edges    []domain.UsageLineageEdge
	Sessions []domain.UsageLineageSession
}

// GetUsageLineage loads the handoff chains of the given sessions. A failed
// read returns an error: unknown must not look like "no history".
func (s *SessionService) GetUsageLineage(ctx context.Context, ownerUserID int64, sessionIDs []int64) (UsageLineageData, error) {
	raw, err := s.sessions.ListSessionLineage(ctx, ownerUserID, sessionIDs)
	if err != nil {
		return UsageLineageData{}, err
	}
	out := UsageLineageData{
		Edges:    make([]domain.UsageLineageEdge, 0, len(raw.Edges)),
		Sessions: make([]domain.UsageLineageSession, 0, len(raw.Sessions)),
	}
	for _, e := range raw.Edges {
		out.Edges = append(out.Edges, domain.UsageLineageEdge{
			PredecessorID: e.PredecessorID, SuccessorID: e.SuccessorID,
			Trigger: domain.HandoffTrigger(e.TriggerKind), RequestedAt: e.RequestedAt, DoneAt: e.DoneAt,
		})
	}
	for _, r := range raw.Sessions {
		out.Sessions = append(out.Sessions, domain.UsageLineageSession{
			ID: r.ID, Code: r.Code, Role: r.Role, Tool: r.Tool, Model: r.Model,
			BillingTier: r.BillingTier, AccountLabel: r.AccountLabel, StartedAt: r.StartedAt, EndedAt: r.EndedAt,
		})
	}
	return out, nil
}

// UsageSessionMinutes is the minute detail of one session in domain shape.
type UsageSessionMinutes struct {
	Found         bool
	Session       domain.UsageLineageSession
	ThreadID      *int64
	ThreadSubject *string
	Minutes       []domain.UsageMinuteInput
	Events        []domain.UsageHandoffEventInput
}

// GetUsageSessionMinutes loads the minute detail of one of the owner's sessions
// over [from, to), with the thread it was launched from when known.
func (s *SessionService) GetUsageSessionMinutes(ctx context.Context, ownerUserID, sessionID int64, from, to time.Time) (UsageSessionMinutes, error) {
	raw, err := s.sessions.GetSessionMinuteDetail(ctx, ownerUserID, sessionID, from, to)
	if err != nil || !raw.Found {
		return UsageSessionMinutes{}, err
	}
	r := raw.Session
	out := UsageSessionMinutes{Found: true, Session: domain.UsageLineageSession{
		ID: r.ID, Code: r.Code, Role: r.Role, Tool: r.Tool, Model: r.Model,
		BillingTier: r.BillingTier, AccountLabel: r.AccountLabel, StartedAt: r.StartedAt, EndedAt: r.EndedAt,
	}}
	for _, m := range raw.Minutes {
		in := domain.UsageMinuteInput{
			Minute: m.Minute, WorkingSeconds: m.WorkingSeconds, Reasoning: m.Reasoning,
			Input: m.Input, Output: m.Output, CacheRead: m.CacheRead,
		}
		if m.CacheWrite != nil {
			in.CacheWrite, in.CacheWriteReported = *m.CacheWrite, true
		}
		if m.Requests != nil {
			in.Requests, in.RequestsReported = *m.Requests, true
		}
		out.Minutes = append(out.Minutes, in)
	}
	for _, e := range raw.Events {
		out.Events = append(out.Events, domain.UsageHandoffEventInput{
			Kind: apiv3.UsageMinuteEventKind(e.Kind), At: e.At, HandoffID: e.HandoffID, TargetSessionID: e.TargetSessionID,
		})
	}
	if actions, err := s.sessions.ListSessionSpawnActions(ctx, []int64{sessionID}); err == nil {
		launches, tids := parseUsageSpawnLaunches(actions)
		if meta, ok := launches[sessionID]; ok && meta.ThreadID != nil {
			out.ThreadID = meta.ThreadID
			if subjects, err := s.sessions.ListThreadSubjectsByIDs(ctx, tids); err == nil {
				if subj, ok := subjects[*meta.ThreadID]; ok && subj != "" {
					out.ThreadSubject = &subj
				}
			}
		}
	}
	return out, nil
}

// usageCycleVolumes reads the volume of every readable quota cycle in one query.
func (s *SessionService) usageCycleVolumes(ctx context.Context, ownerUserID int64, accounts []domain.UsageAccountInput, history []domain.QuotaHistorySample, now time.Time) map[domain.QuotaSeriesKey]domain.UsageCycleVolume {
	cycles := domain.PlanUsageQuotaCycles(accounts, history, now)
	if len(cycles) == 0 {
		return nil
	}
	queries := make([]ports.AccountCycleQuery, len(cycles))
	for i, c := range cycles {
		queries[i] = ports.AccountCycleQuery{AccountID: c.AccountID, From: c.From, To: c.To}
	}
	volumes, err := s.sessions.ListOwnerAccountCycleVolumes(ctx, ownerUserID, queries)
	if err != nil || len(volumes) != len(cycles) {
		return nil
	}
	out := make(map[domain.QuotaSeriesKey]domain.UsageCycleVolume, len(cycles))
	for i, c := range cycles {
		out[c.Key()] = volumes[i]
	}
	return out
}
