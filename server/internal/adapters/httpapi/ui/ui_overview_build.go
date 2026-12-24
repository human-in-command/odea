package ui

import (
	"context"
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

func (h *Handler) buildUIOverviewJSON(ctx context.Context, actor domain.Actor, windowH int) OverviewResponse {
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

	windowStart, bucketMin, buckets, sinceVal := h.overviewWindowBounds(ctx, actor, windowH, now, allTime)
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
		availData = h.loadOverviewAvailabilities(ctx, actor.UserID, now)
		// Count non-system messages in window and aggregate directly into series buckets in SQL.
		series, totalMsgs = h.loadOverviewWindowSeries(ctx, actor, series, windowStart, buckets, bucketMin)

		timer.Mark("window_series")

		// Load repo color slots and optional custom colors for the current user.
		repoSlots, repoColors := h.loadRepoColorSlots(ctx, actor.UserID)

		timer.Mark("repo_colors")

		sessionsOut, listeningCount, busyCount, silentCount, resolveChainCode = h.loadOverviewSessions(ctx, actor, availData, now, presenceCut, windowStart, recentCutoff, allTime, repoSlots, repoColors, domain.OverviewWorkBuckets(windowH), timer)
		timer.Mark("sessions")

		threadsOut, openThreadsCount = h.loadOverviewThreads(ctx, actor, now, recentCutoff, windowStart, allTime, buckets, bucketMin, resolveChainCode, sharedThreadsByTeam, timer)
		timer.Mark("threads")

		humansOut = h.loadOverviewHumans(ctx, actor, windowStart, recentCutoff, timer)
		timer.Mark("humans")

		guestsOut, sharingSummary, orgsOut, teamsOut = h.loadOverviewGuestsSharing(ctx, actor, now, windowStart, recentCutoff, availData, sharedThreadsByTeam, sessionsOut, threadsOut, timer, unread)
		timer.Mark("guests_sharing")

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
	}
}
