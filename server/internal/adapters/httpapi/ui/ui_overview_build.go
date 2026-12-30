package ui

import (
	"context"
	"errors"
	uiapp "odea/server/internal/app/ui"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func computeOverviewPeriod(now time.Time, windowH int) (windowStart time.Time, bucketMin int, buckets int, sinceVal *string) {
	alignGrid := func(bMin, count int) time.Time {
		stepSec := int64(bMin * 60)
		gridUnix := (now.UTC().Unix() / stepSec) * stepSec
		gridNow := time.Unix(gridUnix, 0).UTC()
		return gridNow.Add(-time.Duration((count-1)*bMin) * time.Minute)
	}
	switch windowH {
	case 3:
		return alignGrid(5, 36), 5, 36, nil
	case 24:
		return alignGrid(30, 48), 30, 48, nil
	case 168:
		return alignGrid(240, 42), 240, 42, nil
	case 720:
		ws := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -29)
		return ws, 1440, 30, httpx.PtrOf(ws.Format(time.RFC3339))
	default:
		if windowH <= 0 {
			return alignGrid(5, 36), 5, 36, nil
		}
		bMin := 5
		cnt := (windowH * 60) / bMin
		if cnt <= 0 {
			cnt = 36
		}
		return alignGrid(bMin, cnt), bMin, cnt, nil
	}
}

type overviewSessRow struct {
	id, agentID, machineID, ownerUserID    int64
	ownerDisplayName, code, role           string
	handle, agentName, repo, agentType     string
	startedAt, lastSeenAt                  time.Time
	endedAt                                *time.Time
	wakeMode                               domain.WakeMode
	model, reasoning, delivBlocked         *string
	deliverer                              *string
	delivererAt, heartbeatAt               *time.Time
	ctxUsed, ctxMax                        *int
	mNature, mState, mReason               *string
	mMeasuredAt, mMeasuredFor              *time.Time
	relaunchOf, toolAccountID              *int64
	machine, accountProvider, accountLabel string
	hibernated                             bool
	hibernatedAt                           *time.Time
	spawnParentCode                        *string
	handoffNoteChars                       *int
	handoffState                           string
	accountType                            domain.ToolAccountType
	promptCacheTTL                         domain.CacheWriteTTL
	lastCacheWrite5m, lastCacheWrite1h     int64
}

type overviewSessThCount struct {
	threadID int64
	count    int
	recent   int
}

type overviewThreadRow struct {
	id             int64
	subj           string
	state          string
	thType         string
	lastAct        time.Time
	scope          string
	teamID         *int64
	teamVisibility string
	teamName       string
	orgName        string
}

type overviewThMsgRow struct {
	ts               time.Time
	sCode            string
	aID              *int64
	aType            string
	aName            string
	mName            string
	ownerUserID      int64
	ownerDisplayName string
}

type overviewLast3Row struct {
	tid, mid, agentID, authorOwner int64
	aCode                          *string
	aName, aType, summary, excerpt string
	ts                             time.Time
}

type overviewExtAuthor struct {
	name             string
	owner            string
	agentType        string
	publicNameSource string
	human            bool
	messages         int
}

type overviewHumRow struct {
	aid      int64
	handle   string
	name     string
	mach     string
	repo     string
	lastSeen time.Time
}

// overviewReadCache memoizes per-request team context tags and user presences,
// and keeps the first failed read that must fail the overview.
type overviewReadCache struct {
	teamTags       map[int64][]string
	teamTagsLoaded map[int64]bool
	userPresence   map[int64]*httpx.UiUserPresence
	userPresLoaded map[int64]bool
	err            error
}

// fail keeps the first failed read; an absent row is not a failure.
func (c *overviewReadCache) fail(err error) {
	if c != nil && c.err == nil && err != nil && !errors.Is(err, domain.ErrNotFound) {
		c.err = err
	}
}

func newOverviewReadCache() *overviewReadCache {
	return &overviewReadCache{
		teamTags:       make(map[int64][]string),
		teamTagsLoaded: make(map[int64]bool),
		userPresence:   make(map[int64]*httpx.UiUserPresence),
		userPresLoaded: make(map[int64]bool),
	}
}

func (c *overviewReadCache) seedTeamTags(teamID int64, tags []string) {
	if c == nil || teamID <= 0 || tags == nil {
		return
	}
	c.teamTagsLoaded[teamID] = true
	c.teamTags[teamID] = tags
}

func (c *overviewReadCache) loadTeamTags(ctx context.Context, h *Handler, teamIDs []int64) (map[int64][]string, error) {
	if len(teamIDs) == 0 {
		return c.teamTags, nil
	}
	var missing []int64
	seen := make(map[int64]struct{}, len(teamIDs))
	for _, tid := range teamIDs {
		if tid <= 0 || c.teamTagsLoaded[tid] {
			continue
		}
		if _, dup := seen[tid]; dup {
			continue
		}
		seen[tid] = struct{}{}
		missing = append(missing, tid)
	}
	if len(missing) > 0 {
		fetched, err := h.reads().LoadTeamContextTagsByIDs(ctx, missing)
		if err != nil {
			return nil, err
		}
		for _, tid := range missing {
			c.teamTagsLoaded[tid] = true
			if tags, ok := fetched[tid]; ok {
				c.teamTags[tid] = tags
			}
		}
	}
	return c.teamTags, nil
}

func (c *overviewReadCache) loadUserPresence(ctx context.Context, h *Handler, userIDs []int64) map[int64]*httpx.UiUserPresence {
	if len(userIDs) == 0 {
		return c.userPresence
	}
	var missing []int64
	seen := make(map[int64]struct{}, len(userIDs))
	for _, uid := range userIDs {
		if uid <= 0 || c.userPresLoaded[uid] {
			continue
		}
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		missing = append(missing, uid)
	}
	if len(missing) > 0 {
		fetched := h.reads().PresenceForUsers(ctx, missing)
		for _, uid := range missing {
			c.userPresLoaded[uid] = true
			if p, ok := fetched[uid]; ok {
				c.userPresence[uid] = p
			}
		}
	}
	return c.userPresence
}

func (h *Handler) overviewWindowBounds(ctx context.Context, actor domain.Actor, windowH int, now time.Time, allTime bool, reqCache *overviewReadCache) (windowStart time.Time, bucketMin, buckets int, sinceVal *string) {
	if allTime {
		var firstMsg *time.Time
		if h.deps.UI != nil && actor.UserID > 0 {
			var err error
			firstMsg, err = h.deps.UI.GetOverviewFirstMessageAt(ctx, actor.UserID)
			reqCache.fail(err)
		}
		today := now.UTC().Truncate(24 * time.Hour)
		startDay := today
		if firstMsg != nil && !firstMsg.IsZero() {
			fmDay := firstMsg.UTC().Truncate(24 * time.Hour)
			if fmDay.Before(startDay) {
				startDay = fmDay
			}
		}
		windowStart = startDay
		bucketMin = 1440
		buckets = int(today.Sub(startDay)/(24*time.Hour)) + 1
		if buckets < 1 {
			buckets = 1
		}
		sinceVal = httpx.PtrOf(windowStart.Format(time.RFC3339))
	} else {
		windowStart, bucketMin, buckets, sinceVal = computeOverviewPeriod(now, windowH)
	}
	return windowStart, bucketMin, buckets, sinceVal
}

func (h *Handler) loadOverviewWindowSeries(ctx context.Context, actor domain.Actor, series []int, windowStart time.Time, buckets, bucketMin int, reqCache *overviewReadCache) ([]int, int) {
	totalMsgs := 0
	if h.deps.UI == nil {
		return series, totalMsgs
	}
	rows, err := h.deps.UI.ListOverviewWindowSeriesBuckets(ctx, actor.UserID, windowStart, buckets, bucketMin)
	reqCache.fail(err)
	for _, row := range rows {
		idx := row.Bucket
		if idx < 0 {
			idx = 0
		}
		if idx >= buckets {
			idx = buckets - 1
		}
		series[idx] += row.Count
		totalMsgs += row.Count
	}
	return series, totalMsgs
}

func (h *Handler) loadRepoColorSlots(ctx context.Context, userID int64) (map[string]int, map[string]string, error) {
	repoSlots := make(map[string]int)
	repoColors := make(map[string]string)
	if h.deps.UI == nil {
		return repoSlots, repoColors, nil
	}
	rows, err := h.deps.UI.ListRepoColorSlots(ctx, userID)
	if err != nil {
		return repoSlots, repoColors, err
	}
	for _, row := range rows {
		repoSlots[row.Repo] = row.Slot
		if row.Color != nil && *row.Color != "" {
			repoColors[row.Repo] = *row.Color
		}
	}
	return repoSlots, repoColors, nil
}

func (h *Handler) buildUIOverviewJSON(ctx context.Context, actor domain.Actor, windowH int) (OverviewResponse, error) {
	if windowH < 0 {
		windowH = 3
	}
	const silentDeadMin = 30
	timer := httpx.StageTimerFromContext(ctx)
	unread := uiapp.NewUnreadParts(h.deps.Logger)
	now := h.deps.Clock.Now().UTC()
	recentCutoff := now.Add(-10 * time.Minute)
	presenceCut := now.Add(-time.Duration(silentDeadMin) * time.Minute)
	allTime := windowH == 0

	reqCache := newOverviewReadCache()
	windowStart, bucketMin, buckets, sinceVal := h.overviewWindowBounds(ctx, actor, windowH, now, allTime, reqCache)
	series := make([]int, buckets)
	sessionsOut := make([]OverviewSession, 0)
	threadsOut := make([]overviewThread, 0)
	humansOut := make([]overviewHuman, 0)
	guestsOut := make([]overviewGuest, 0)
	availData := overviewSharingData{
		liaisonsBySession: make(map[int64][]overviewSessionLiaison),
		topLevelLiaisons:  make([]overviewLiaison, 0),
		agentsByTeam:      make(map[int64][]overviewTeamAgent),
	}
	sharedThreadsByTeam := make(map[int64][]overviewSharedThreadSummary)
	orgsOut := make([]overviewOrg, 0)
	teamsOut := make([]overviewTeam, 0)
	sharingSummary := overviewSharing{
		Active:        false,
		Organizations: orgsOut,
		Teams:         teamsOut,
	}

	totalMsgs := 0
	openThreadsCount := 0
	listeningCount := 0
	busyCount := 0
	silentCount := 0
	var resolveChainCode func(string) string

	if h.deps.DBReady && actor.UserID > 0 {
		availData = h.loadOverviewAvailabilities(ctx, actor.UserID, now, reqCache)
		// Count non-system messages in window and aggregate directly into series buckets in SQL.
		series, totalMsgs = h.loadOverviewWindowSeries(ctx, actor, series, windowStart, buckets, bucketMin, reqCache)

		timer.Mark("window_series")

		// Load repo color slots and optional custom colors for the current user.
		repoSlots, repoColors, err := h.loadRepoColorSlots(ctx, actor.UserID)
		reqCache.fail(err)

		timer.Mark("repo_colors")

		sessionsOut, listeningCount, busyCount, silentCount, resolveChainCode = h.loadOverviewSessions(ctx, actor, availData, now, presenceCut, windowStart, recentCutoff, allTime, repoSlots, repoColors, domain.OverviewWorkBuckets(windowH))
		timer.Mark("sessions")

		threadsOut, openThreadsCount = h.loadOverviewThreads(ctx, actor, now, recentCutoff, windowStart, allTime, buckets, bucketMin, resolveChainCode, sharedThreadsByTeam, reqCache)
		timer.Mark("threads")

		humansOut = h.loadOverviewHumans(ctx, actor, windowStart, recentCutoff, reqCache)
		timer.Mark("humans")

		guestsOut, sharingSummary, orgsOut, teamsOut = h.loadOverviewGuestsSharing(ctx, actor, now, windowStart, recentCutoff, availData, sharedThreadsByTeam, sessionsOut, threadsOut, unread, reqCache)
		timer.Mark("guests_sharing")

	}

	if reqCache.err != nil {
		return OverviewResponse{}, reqCache.err
	}

	return OverviewResponse{
		Unread: unread.List(),
		Window: overviewWindow{
			H:         windowH,
			BucketMin: bucketMin,
			Buckets:   buckets,
			Since:     sinceVal,
			Series:    series,
			Recent: overviewRecentMeta{
				BucketMin: 5,
				Buckets:   24,
			},
			Counts: overviewCounts{
				Messages:  totalMsgs,
				Threads:   openThreadsCount,
				Listening: listeningCount,
				Silent:    silentCount,
				Busy:      busyCount,
				Humans:    len(humansOut),
				Guests:    len(guestsOut),
			},
			Thresholds: overviewThresholds{
				ThreadActiveMin: 10,
				ThreadIdleMin:   60,
				PulseWindowS:    45,
				SilentDeadMin:   silentDeadMin,
				RecentMin:       10,
			},
			Sessions: sessionsOut,
			Threads:  threadsOut,
			Humans:   humansOut,
			Guests:   guestsOut,
		},
		Liaisons:      availData.topLevelLiaisons,
		Sharing:       sharingSummary,
		Organizations: orgsOut,
		Teams:         teamsOut,
		WindowS:       45,
	}, nil
}
