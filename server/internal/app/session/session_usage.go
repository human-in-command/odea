package session

import (
	"context"
	"encoding/json"
	"fmt"
	"odea/shared/apiv3"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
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
	Sessions       []sessionports.UsageSessionRow
	SessionIDs     []int64
	Launches       map[int64]SessionLaunchMeta
	ThreadSubjects map[int64]string
	Samples        map[int64][]domain.UsageMinuteSample
	CacheMinutes   map[int64][]domain.UsageCacheMinute
	CostMinutes    map[int64][]domain.UsageCostMinute
	MessageCounts  map[int64]sessionports.SessionMessageCounts
	QuotaHistory   []domain.QuotaHistorySample
	MeasuredSince  *time.Time
	// Handoffs are the owner's handoffs requested in the window. They are only
	// meaningful when HandoffsLoaded: a failed read is unknown, not "none".
	Handoffs       []sessionports.HandoffUsageRow
	HandoffsLoaded bool
	// Unread names the secondary reads that failed: their part of the snapshot
	// is empty and says nothing about what is stored.
	Unread []apiv3.UnreadPart
}

// UIUsageViewOptions controls which optional secondary reads GetUIUsageViewData performs.
type UIUsageViewOptions struct {
	IncludeSubscriptions bool
	IncludeCacheMinutes  bool
	IncludeMessageCounts bool
}

// GetUIUsageSnapshot loads repository colors, usage sessions, spawn metadata,
// origin thread subjects, minute-bucketed usage samples, non-system message
// counts, and quota_history readings. A failed read of the sessions is an error;
// any other failed read is named in Unread.
func (s *Service) GetUIUsageSnapshot(
	ctx context.Context,
	ownerUserID int64,
	since, until time.Time,
	win domain.UsageWindow,
) (UIUsageSnapshot, error) {
	snap, _, err := s.GetUIUsageViewData(ctx, ownerUserID, since, until, win, until, UIUsageViewOptions{
		IncludeCacheMinutes:  true,
		IncludeMessageCounts: true,
	})
	return snap, err
}

// GetUIUsageViewData loads both the window snapshot and (when
// opts.IncludeSubscriptions is true) the owner's subscriptions data in one pass,
// sharing the quota_history read across both ranges.
func (s *Service) GetUIUsageViewData(
	ctx context.Context,
	ownerUserID int64,
	since, until time.Time,
	win domain.UsageWindow,
	now time.Time,
	opts UIUsageViewOptions,
) (UIUsageSnapshot, *UsageSubscriptionsData, error) {
	snap := UIUsageSnapshot{
		RepoSlots:      make(map[string]int),
		Launches:       make(map[int64]SessionLaunchMeta),
		ThreadSubjects: make(map[int64]string),
		Samples:        make(map[int64][]domain.UsageMinuteSample),
		CacheMinutes:   make(map[int64][]domain.UsageCacheMinute),
		CostMinutes:    make(map[int64][]domain.UsageCostMinute),
		MessageCounts:  make(map[int64]sessionports.SessionMessageCounts),
	}

	unread := shared.NewUnreadParts(nil)
	if rc, err := s.stores.Usage.ListOwnerRepoColors(ctx, ownerUserID); unread.Read(ctx, apiv3.UnreadPartRepoColors, err) && rc != nil {
		snap.RepoSlots = rc
	}

	if err := s.loadUsageWindow(ctx, &snap, ownerUserID, since, until, win, opts.IncludeCacheMinutes); err != nil {
		return UIUsageSnapshot{}, nil, err
	}

	if len(snap.SessionIDs) > 0 {
		s.populateUsageSessionMetadata(ctx, &snap, unread)
		if opts.IncludeMessageCounts {
			if msgs, err := s.stores.Usage.ListSessionMessageCounts(ctx, snap.SessionIDs, since, until); unread.Read(ctx, apiv3.UnreadPartMessageCounts, err) && msgs != nil {
				snap.MessageCounts = msgs
			}
		}
	}

	if oldest, err := s.stores.Usage.GetOldestActivityMinute(ctx); unread.Read(ctx, apiv3.UnreadPartMeasuredSince, err) {
		snap.MeasuredSince = oldest
	}

	if hs, err := s.stores.Usage.ListOwnerHandoffUsage(ctx, ownerUserID, since, until); unread.Read(ctx, apiv3.UnreadPartHandoffs, err) {
		snap.Handoffs = hs
		snap.HandoffsLoaded = true
	}

	subData := s.loadUsageQuotaAndSubscriptions(ctx, ownerUserID, since, until, now, opts.IncludeSubscriptions, &snap, unread)
	snap.Unread = unread.List()
	return snap, subData, nil
}

// loadUsageWindow loads the sessions of the window and their minutes: the read
// that carries the answer, so its failure is an error.
func (s *Service) loadUsageWindow(ctx context.Context, snap *UIUsageSnapshot, ownerUserID int64, since, until time.Time, win domain.UsageWindow, cacheMinutes bool) error {
	bundle, err := s.stores.UsageBatch.LoadUsageWindowBundle(ctx, ownerUserID, since, until, win.Step.Seconds(), int64(win.Bars()-1), cacheMinutes)
	if err != nil {
		return fmt.Errorf("load usage window: %w", err)
	}
	snap.Sessions = bundle.Sessions
	if bundle.Samples != nil {
		snap.Samples = bundle.Samples
	}
	if bundle.CacheMinutes != nil {
		snap.CacheMinutes = bundle.CacheMinutes
	}
	if bundle.CostMinutes != nil {
		snap.CostMinutes = bundle.CostMinutes
	}
	snap.SessionIDs = make([]int64, 0, len(bundle.Sessions))
	for _, r := range bundle.Sessions {
		snap.SessionIDs = append(snap.SessionIDs, r.ID)
	}
	return nil
}

func (s *Service) populateUsageSessionMetadata(ctx context.Context, snap *UIUsageSnapshot, unread *shared.UnreadParts) {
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
	s.loadNullSpawnLaunches(ctx, snap, nullSpawnIDs, tidSet, unread)
	s.loadUsageThreadSubjects(ctx, snap, tidSet, unread)
}

func (s *Service) loadNullSpawnLaunches(ctx context.Context, snap *UIUsageSnapshot, nullSpawnIDs []int64, tidSet map[int64]struct{}, unread *shared.UnreadParts) {
	if len(nullSpawnIDs) == 0 {
		return
	}
	actions, err := s.stores.LaunchUsage.ListSessionSpawnActions(ctx, nullSpawnIDs)
	if !unread.Read(ctx, apiv3.UnreadPartSessionLaunches, err) {
		return
	}
	fbLaunches, fbTIDs := parseUsageSpawnLaunches(actions)
	for sid, meta := range fbLaunches {
		snap.Launches[sid] = meta
	}
	for _, tid := range fbTIDs {
		tidSet[tid] = struct{}{}
	}
}

func (s *Service) loadUsageThreadSubjects(ctx context.Context, snap *UIUsageSnapshot, tidSet map[int64]struct{}, unread *shared.UnreadParts) {
	if len(tidSet) == 0 {
		return
	}
	tids := make([]int64, 0, len(tidSet))
	for tid := range tidSet {
		tids = append(tids, tid)
	}
	if subjs, err := s.stores.LaunchUsage.ListThreadSubjectsByIDs(ctx, tids); unread.Read(ctx, apiv3.UnreadPartThreadSubjects, err) && subjs != nil {
		snap.ThreadSubjects = subjs
	}
}

func (s *Service) loadUsageQuotaAndSubscriptions(
	ctx context.Context,
	ownerUserID int64,
	since, until, now time.Time,
	includeSubscriptions bool,
	snap *UIUsageSnapshot,
	unread *shared.UnreadParts,
) *UsageSubscriptionsData {
	if !includeSubscriptions {
		if qh, err := s.stores.AccountUsage.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, since, until); unread.Read(ctx, apiv3.UnreadPartQuotaHistory, err) {
			snap.QuotaHistory = qh
		}
		return nil
	}
	subUntil := now.UTC()
	subSince := subUntil.Add(-usageQuotaHistorySpan)
	var subQH []domain.QuotaHistorySample
	if quotaHistoryRangesOverlap(since, until, subSince, subUntil) {
		qhSince, qhUntil := QuotaHistoryUnionRange(since, until, subSince, subUntil)
		allQH, err := s.stores.AccountUsage.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, qhSince, qhUntil)
		if !unread.Read(ctx, apiv3.UnreadPartQuotaHistory, err) {
			unread.Read(ctx, apiv3.UnreadPartSubscriptions, err)
			return nil
		}
		snap.QuotaHistory = FilterQuotaHistoryRange(allQH, since, until)
		subQH = FilterQuotaHistoryRange(allQH, subSince, subUntil)
	} else {
		if qh, err := s.stores.AccountUsage.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, since, until); unread.Read(ctx, apiv3.UnreadPartQuotaHistory, err) {
			snap.QuotaHistory = qh
		}
		qh, err := s.stores.AccountUsage.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, subSince, subUntil)
		if !unread.Read(ctx, apiv3.UnreadPartSubscriptions, err) {
			return nil
		}
		subQH = qh
	}
	accAndSum, err := s.stores.UsageBatch.LoadOwnerUsageAccountsAndSummary(ctx, ownerUserID, now)
	if !unread.Read(ctx, apiv3.UnreadPartSubscriptions, err) {
		return nil
	}
	sub := s.buildUsageSubscriptionsData(ctx, ownerUserID, now, accAndSum.Accounts, accAndSum.Summary, subQH, unread)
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
func (s *Service) GetOldestActivityMinute(ctx context.Context) (*time.Time, error) {
	return s.stores.Usage.GetOldestActivityMinute(ctx)
}

// GetOwnerAccountUsageSummary loads trailing 24h and 7d real observed token
// usage per tool account and provider for the Subscriptions screen and ribbon.
func (s *Service) GetOwnerAccountUsageSummary(
	ctx context.Context,
	ownerUserID int64,
	now time.Time,
) (sessionports.OwnerAccountUsageSummary, error) {
	return s.stores.AccountUsage.ListOwnerAccountUsageSummary(ctx, ownerUserID, now)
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

func parseUsageSpawnLaunches(actions []sessionports.SessionSpawnActionRow) (map[int64]SessionLaunchMeta, []int64) {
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
func (s *Service) GetUsageSubscriptionsData(ctx context.Context, ownerUserID int64, now time.Time) (UsageSubscriptionsData, error) {
	accAndSum, err := s.stores.UsageBatch.LoadOwnerUsageAccountsAndSummary(ctx, ownerUserID, now)
	if err != nil {
		return UsageSubscriptionsData{}, err
	}
	history, err := s.stores.AccountUsage.ListOwnerQuotaHistoryInRange(ctx, ownerUserID, now.Add(-usageQuotaHistorySpan), now)
	if err != nil {
		return UsageSubscriptionsData{}, err
	}
	return s.buildUsageSubscriptionsData(ctx, ownerUserID, now, accAndSum.Accounts, accAndSum.Summary, history, shared.NewUnreadParts(nil)), nil
}

func (s *Service) buildUsageSubscriptionsData(
	ctx context.Context,
	ownerUserID int64,
	now time.Time,
	rows []sessionports.UsageAccountRow,
	summary sessionports.OwnerAccountUsageSummary,
	history []domain.QuotaHistorySample,
	unread *shared.UnreadParts,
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
	return UsageSubscriptionsData{Accounts: accounts, History: history, Volumes: s.usageCycleVolumes(ctx, ownerUserID, accounts, history, now, unread)}
}

// UsageLineageData is the handoff chains touching a set of sessions, in the
// domain shape the usage screen builds lineages from.
type UsageLineageData struct {
	Edges    []domain.UsageLineageEdge
	Sessions []domain.UsageLineageSession
}

// GetUsageLineage loads the handoff chains of the given sessions. A failed
// read returns an error: unknown must not look like "no history".
func (s *Service) GetUsageLineage(ctx context.Context, ownerUserID int64, sessionIDs []int64) (UsageLineageData, error) {
	raw, err := s.stores.Usage.ListSessionLineage(ctx, ownerUserID, sessionIDs)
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
	Unread        []apiv3.UnreadPart
}

// GetUsageSessionMinutes loads the minute detail of one of the owner's sessions
// over [from, to), with the thread it was launched from when known.
func (s *Service) GetUsageSessionMinutes(ctx context.Context, ownerUserID, sessionID int64, from, to time.Time) (UsageSessionMinutes, error) {
	raw, err := s.stores.Usage.GetSessionMinuteDetail(ctx, ownerUserID, sessionID, from, to)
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
	s.loadUsageMinutesThread(ctx, &out, sessionID)
	return out, nil
}

// loadUsageMinutesThread adds the thread the session was launched from.
func (s *Service) loadUsageMinutesThread(ctx context.Context, out *UsageSessionMinutes, sessionID int64) {
	unread := shared.NewUnreadParts(nil)
	defer func() { out.Unread = unread.List() }()
	actions, err := s.stores.LaunchUsage.ListSessionSpawnActions(ctx, []int64{sessionID})
	if !unread.Read(ctx, apiv3.UnreadPartSessionLaunches, err) {
		return
	}
	launches, tids := parseUsageSpawnLaunches(actions)
	meta, ok := launches[sessionID]
	if !ok || meta.ThreadID == nil {
		return
	}
	out.ThreadID = meta.ThreadID
	subjects, err := s.stores.LaunchUsage.ListThreadSubjectsByIDs(ctx, tids)
	if !unread.Read(ctx, apiv3.UnreadPartThreadSubjects, err) {
		return
	}
	if subj, ok := subjects[*meta.ThreadID]; ok && subj != "" {
		out.ThreadSubject = &subj
	}
}

// usageCycleVolumes reads the volume of every readable quota cycle in one query.
func (s *Service) usageCycleVolumes(ctx context.Context, ownerUserID int64, accounts []domain.UsageAccountInput, history []domain.QuotaHistorySample, now time.Time, unread *shared.UnreadParts) map[domain.QuotaSeriesKey]domain.UsageCycleVolume {
	cycles := domain.PlanUsageQuotaCycles(accounts, history, now)
	if len(cycles) == 0 {
		return nil
	}
	queries := make([]sessionports.AccountCycleQuery, len(cycles))
	for i, c := range cycles {
		queries[i] = sessionports.AccountCycleQuery{AccountID: c.AccountID, From: c.From, To: c.To}
	}
	volumes, err := s.stores.AccountUsage.ListOwnerAccountCycleVolumes(ctx, ownerUserID, queries)
	if err == nil && len(volumes) != len(cycles) {
		err = fmt.Errorf("read %d cycle volumes for %d cycles", len(volumes), len(cycles))
	}
	if !unread.Read(ctx, apiv3.UnreadPartCycleVolumes, err) {
		return nil
	}
	out := make(map[domain.QuotaSeriesKey]domain.UsageCycleVolume, len(cycles))
	for i, c := range cycles {
		out[c.Key()] = volumes[i]
	}
	return out
}
