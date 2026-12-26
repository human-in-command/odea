package session

import (
	"context"
	"fmt"
	"sort"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

type ActivitySnapshot struct {
	Sessions      []sessionports.ActivitySessionRow
	SessionIDs    []int64
	LastMessages  map[int64]time.Time
	LastHourBySID map[int64]sessionports.ActivityHourSummary
}

type ActivityHistorySlice struct {
	Index              int
	WorkingSeconds     int
	InputTokens        int64
	OutputTokens       int64
	CacheReadTokens    int64
	CacheWriteTokens   int64
	CacheWriteReported bool
	Requests           int
	RequestsReported   bool
}

type ActivityHistorySession struct {
	ID      int64
	Code    string
	Role    string
	Agent   string
	Tool    string
	Machine string
	Ended   bool
	Slices  []ActivityHistorySlice
}

// GetActivitySnapshot loads visible active sessions and secondary summaries.
func (s *Service) GetActivitySnapshot(
	ctx context.Context,
	actor domain.Actor,
	machineFilter string,
	now time.Time,
) (ActivitySnapshot, error) {
	rows, err := s.stores.Activity.ListVisibleActivitySessions(ctx, actor.PlatformAdmin, actor.UserID, machineFilter)
	if err != nil {
		return ActivitySnapshot{}, err
	}

	sids := make([]int64, 0, len(rows))
	for _, r := range rows {
		sids = append(sids, r.SessionID)
	}

	lastMsgs := make(map[int64]time.Time, len(sids))
	lastHour := make(map[int64]sessionports.ActivityHourSummary, len(sids))
	if len(sids) > 0 {
		if lm, lmErr := s.stores.Activity.ListSessionLastMessages(ctx, sids, actor.PlatformAdmin, actor.UserID); lmErr == nil {
			lastMsgs = lm
		}
		since := now.UTC().Add(-time.Hour).Truncate(time.Minute)
		if lh, lhErr := s.stores.Activity.SumSessionActivityMinutesSince(ctx, sids, since); lhErr == nil {
			lastHour = lh
		}
	}

	return ActivitySnapshot{
		Sessions:      rows,
		SessionIDs:    sids,
		LastMessages:  lastMsgs,
		LastHourBySID: lastHour,
	}, nil
}

type activityHistoryAcc struct {
	id      int64
	code    string
	role    string
	agent   string
	tool    string
	machine string
	ended   bool
	slices  map[int]*ActivityHistorySlice
}

// GetActivityHistory aggregates minute rows in [baseStart, now) into step buckets.
func (s *Service) GetActivityHistory(
	ctx context.Context,
	actor domain.Actor,
	machineFilter string,
	sinceMin, stepMin int,
	now time.Time,
) ([]ActivityHistorySession, time.Time, error) {
	nowUTC := now.UTC()
	baseStart := nowUTC.Add(-time.Duration(sinceMin) * time.Minute).Truncate(time.Minute)

	rows, err := s.stores.Activity.ListActivityHistoryMinutes(ctx, baseStart, nowUTC, actor.UserID, machineFilter)
	if err != nil {
		return nil, baseStart, fmt.Errorf("query activity history: %w", err)
	}

	bySess := make(map[int64]*activityHistoryAcc)
	var sessOrder []int64
	for _, row := range rows {
		t := row.Minute.UTC()
		if t.Before(baseStart) || !t.Before(nowUTC) {
			continue
		}
		idx := int(t.Sub(baseStart).Minutes()) / stepMin
		if idx < 0 {
			continue
		}
		acc := bySess[row.SessionID]
		if acc == nil {
			acc = &activityHistoryAcc{
				id:      row.SessionID,
				code:    row.Code,
				role:    row.Role,
				agent:   row.AgentName,
				tool:    row.AgentType,
				machine: row.MachineName,
				ended:   row.Ended,
				slices:  make(map[int]*ActivityHistorySlice),
			}
			bySess[row.SessionID] = acc
			sessOrder = append(sessOrder, row.SessionID)
		}
		sl := acc.slices[idx]
		if sl == nil {
			sl = &ActivityHistorySlice{Index: idx}
			acc.slices[idx] = sl
		}
		sl.WorkingSeconds += row.WorkingSeconds
		sl.InputTokens += row.InputTokens
		sl.OutputTokens += row.OutputTokens
		sl.CacheReadTokens += row.CacheReadTokens
		if row.CacheWriteTokens != nil {
			sl.CacheWriteTokens += *row.CacheWriteTokens
			sl.CacheWriteReported = true
		}
		if row.Requests != nil {
			sl.Requests += *row.Requests
			sl.RequestsReported = true
		}
	}

	return buildOrderedHistorySessions(sessOrder, bySess), baseStart, nil
}

const planTokenWindow = 7 * 24 * time.Hour

// GetPlanTokenTotals returns the per-tool hourly token totals of ownerUserID
// over [start, now), grouped in SQL, sorted by tool then hour.
func (s *Service) GetPlanTokenTotals(
	ctx context.Context,
	ownerUserID int64,
	now time.Time,
) ([]sessionports.ToolTokenTotal, time.Time, error) {
	nowUTC := now.UTC()
	start := nowUTC.Add(-planTokenWindow).Truncate(time.Minute)
	rows, err := s.stores.Activity.ListOwnerToolTokenHours(ctx, ownerUserID, start, nowUTC)
	if err != nil {
		return nil, start, fmt.Errorf("query plan token totals: %w", err)
	}
	byTool := make(map[string][]sessionports.ToolTokenPoint)
	for _, row := range rows {
		if row.Tool == "" || row.Tokens <= 0 {
			continue
		}
		byTool[row.Tool] = append(byTool[row.Tool], sessionports.ToolTokenPoint{Hour: row.Hour, Tokens: row.Tokens})
	}
	tools := make([]string, 0, len(byTool))
	for tool := range byTool {
		tools = append(tools, tool)
	}
	sort.Strings(tools)
	out := make([]sessionports.ToolTokenTotal, 0, len(tools))
	for _, tool := range tools {
		points := byTool[tool]
		sort.Slice(points, func(i, j int) bool { return points[i].Hour < points[j].Hour })
		merged := points[:0]
		for _, p := range points {
			if n := len(merged); n > 0 && merged[n-1].Hour == p.Hour {
				merged[n-1].Tokens += p.Tokens
				continue
			}
			merged = append(merged, p)
		}
		out = append(out, sessionports.ToolTokenTotal{Tool: tool, Points: merged})
	}
	return out, start, nil
}

func buildOrderedHistorySessions(
	sessOrder []int64,
	bySess map[int64]*activityHistoryAcc,
) []ActivityHistorySession {
	out := make([]ActivityHistorySession, 0, len(sessOrder))
	for _, sid := range sessOrder {
		acc := bySess[sid]
		idxs := make([]int, 0, len(acc.slices))
		for idx := range acc.slices {
			idxs = append(idxs, idx)
		}
		sort.Ints(idxs)

		slices := make([]ActivityHistorySlice, 0, len(idxs))
		for _, idx := range idxs {
			slices = append(slices, *acc.slices[idx])
		}
		out = append(out, ActivityHistorySession{
			ID:      acc.id,
			Code:    acc.code,
			Role:    acc.role,
			Agent:   acc.agent,
			Tool:    acc.tool,
			Machine: acc.machine,
			Ended:   acc.ended,
			Slices:  slices,
		})
	}
	return out
}
