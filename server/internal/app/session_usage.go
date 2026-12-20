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
	snap, _, err := s.GetUIUsageViewData(ctx, ownerUserID, since, until, win, until, false)
	return snap, err
}

// GetUIUsageViewData loads both the window snapshot and (when
// includeSubscriptions is true) the owner's subscriptions data in one pass,
// sharing the quota_history read across both ranges.
func (s *SessionService) GetUIUsageViewData(
	ctx context.Context,
	ownerUserID int64,
	since, until time.Time,
	win domain.UsageWindow,
	now time.Time,
	includeSubscriptions bool,
) (UIUsageSnapshot, *UsageSubscriptionsData, error) {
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

	if bundle, err := s.sessions.LoadUsageWindowBundle(ctx, ownerUserID, since, until, win.Step.Seconds(), int64(win.Bars()-1)); err == nil {
		snap.Sessions = bundle.Sessions
		if bundle.Samples != nil {
			snap.Samples = bundle.Samples
		}
		if bundle.CacheMinutes != nil {
			snap.CacheMinutes = bundle.CacheMinutes
		}
		snap.SessionIDs = make([]int64, 0, len(bundle.Sessions))
		for _, r := range bundle.Sessions {
			snap.SessionIDs = append(snap.SessionIDs, r.ID)
		}
	}

	if len(snap.SessionIDs) > 0 {
		s.populateUsageSessionMetadata(ctx, &snap, since, until)
	}

	if oldest, err := s.sessions.GetOldestActivityMinute(ctx); err == nil {
		snap.MeasuredSince = oldest
	}

	if hs, err := s.sessions.ListOwnerHandoffUsage(ctx, ownerUserID, since, until); err == nil {
		snap.Handoffs = hs
		snap.HandoffsLoaded = true
	}

	subData := s.loadUsageQuotaAndSubscriptions(ctx, ownerUserID, since, until, now, includeSubscriptions, &snap)
	return snap, subData, nil
}

func (s *SessionService) populateUsageSessionMetadata(ctx context.Context, snap *UIUsageSnapshot, since, until time.Time) {
	tidSet := make(map[int64]struct{})
	var nullSpawnIDs []int64
	for _, r := range snap.Sessions {
		if r.SpawnActionID == nil {
			nullSpawnIDs = append(nullSpawnIDs, r.ID)
			continue
		}
		if !isUsageSpawnActionType(r.SpawnActionType) {
			continue
		}
		snap.Launches[r.ID] = SessionLaunchMeta{
			Launcher:      formatUsageLauncher(r.SpawnRequesterHandle),
			ThreadID:      r.SpawnOriginThreadID,
			ParametersRaw: r.SpawnParameters,
		}
		if r.SpawnOriginThreadID != nil && *r.SpawnOriginThreadID > 0 {
			tidSet[*r.SpawnOriginThreadID] = struct{}{}
		}
	}
	if len(nullSpawnIDs) > 0 {
		if actions, err := s.sessions.ListSessionSpawnActions(ctx, nullSpawnIDs); err == nil {
			fbLaunches, fbTIDs := parseUsageSpawnLaunches(actions)
			for sid, meta := range fbLaunches {
				snap.Launches[sid] = meta
			}
			for _, tid := range fbTIDs {
				tidSet[tid] = struct{}{}
			}
		}
	}
	if len(tidSet) > 0 {
		tids := make([]int64, 0, len(tidSet))
		for tid := range tidSet {
			tids = append(tids, tid)
		}
		if subjs, err := s.sessions.ListThreadSubjectsByIDs(ctx, tids); err == nil && subjs != nil {
			snap.ThreadSubjects = subjs
		}
	}
	if msgs, err := s.sessions.ListSessionMessageCounts(ctx, snap.SessionIDs, since, until); err == nil && msgs != nil {
		snap.MessageCounts = msgs
	}
}

func (s *SessionService) loadUsageQuotaAndSubscriptions(
	ctx context.Context,
	ownerUserID int64,
	since, until, now time.Time,
	includeSubscriptions bool,
	snap *UIUsageSnapshot,
) *UsageSubscriptionsData {
	if !includeSubscriptions {
		if qh, err := s.sessions.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, since, until); err == nil {
			snap.QuotaHistory = qh
		}
		return nil
	}
	subUntil := now.UTC()
	subSince := subUntil.Add(-usageQuotaHistorySpan)
	var subQH []domain.QuotaHistorySample
	if quotaHistoryRangesOverlap(since, until, subSince, subUntil) {
		qhSince, qhUntil := QuotaHistoryUnionRange(since, until, subSince, subUntil)
		allQH, err := s.sessions.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, qhSince, qhUntil)
		if err != nil {
			return nil
		}
		snap.QuotaHistory = FilterQuotaHistoryRange(allQH, since, until)
		subQH = FilterQuotaHistoryRange(allQH, subSince, subUntil)
	} else {
		if qh, err := s.sessions.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, since, until); err == nil {
			snap.QuotaHistory = qh
		}
		qh, err := s.sessions.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, subSince, subUntil)
		if err != nil {
			return nil
		}
		subQH = qh
	}
	accAndSum, err := s.sessions.LoadOwnerUsageAccountsAndSummary(ctx, ownerUserID, now)
	if err != nil {
		return nil
	}
	sub := s.buildUsageSubscriptionsData(ctx, ownerUserID, now, accAndSum.Accounts, accAndSum.Summary, subQH)
	return &sub
}

// quotaHistoryRangesOverlap reports whether the two inclusive ranges share
// at least one instant, so one read can serve both.
func quotaHistoryRangesOverlap(aSince, aUntil, bSince, bUntil time.Time) bool {
	return !aUntil.Before(bSince) && !bUntil.Before(aSince)
}

// QuotaHistoryUnionRange returns the smallest [from, to] interval covering
// both [since, until] and [subSince, subUntil].
func QuotaHistoryUnionRange(since, until, subSince, subUntil time.Time) (time.Time, time.Time) {
	from, to := since, until
	if subSince.Before(from) {
		from = subSince
	}
	if subUntil.After(to) {
		to = subUntil
	}
	return from, to
}

// FilterQuotaHistoryRange returns the chronological subset of samples whose
// MeasuredAt falls within [since, until] inclusive.
func FilterQuotaHistoryRange(samples []domain.QuotaHistorySample, since, until time.Time) []domain.QuotaHistorySample {
	if len(samples) == 0 {
		return nil
	}
	var out []domain.QuotaHistorySample
	for _, sample := range samples {
		if !sample.MeasuredAt.Before(since) && !sample.MeasuredAt.After(until) {
			out = append(out, sample)
		}
	}
	return out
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

func formatUsageLauncher(requesterHandle string) string {
	launcher := requesterHandle
	if idx := strings.IndexByte(launcher, '@'); idx > 0 {
		launcher = launcher[:idx]
	}
	if launcher == "" {
		return "?"
	}
	return launcher
}

func parseUsageSpawnLaunches(actions []ports.SessionSpawnActionRow) (map[int64]SessionLaunchMeta, []int64) {
	launches := make(map[int64]SessionLaunchMeta)
	tidSet := make(map[int64]struct{})
	for _, a := range actions {
		sid := a.SessionID
		if sid <= 0 && len(a.ResultRaw) > 0 {
			var res struct {
				SessionID int64 `json:"session_id"`
			}
			if json.Unmarshal(a.ResultRaw, &res) == nil {
				sid = res.SessionID
			}
		}
		if sid <= 0 {
			continue
		}
		launches[sid] = SessionLaunchMeta{
			Launcher:      formatUsageLauncher(a.RequesterHandle),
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
	accAndSum, err := s.sessions.LoadOwnerUsageAccountsAndSummary(ctx, ownerUserID, now)
	if err != nil {
		return UsageSubscriptionsData{}, err
	}
	history, err := s.sessions.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, now.Add(-usageQuotaHistorySpan), now)
	if err != nil {
		return UsageSubscriptionsData{}, err
	}
	return s.buildUsageSubscriptionsData(ctx, ownerUserID, now, accAndSum.Accounts, accAndSum.Summary, history), nil
}

func (s *SessionService) buildUsageSubscriptionsData(
	ctx context.Context,
	ownerUserID int64,
	now time.Time,
	rows []ports.UsageAccountRow,
	summary ports.OwnerAccountUsageSummary,
	history []domain.QuotaHistorySample,
) UsageSubscriptionsData {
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
	return UsageSubscriptionsData{Accounts: accounts, History: history, Volumes: s.usageCycleVolumes(ctx, ownerUserID, accounts, history, now)}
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
