package ui

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

const (
	recentPageLimit    = 200
	recentColdStartMax = 60
)

// recentResponse is what the interface polls for new messages, delivery
// receipts and session activity. messages repeats items for older readers.
// Fields follow the sorted JSON names, the order the former map encoder used.
type recentResponse struct {
	ActivityRev string           `json:"activity_rev"`
	DeliveredAt string           `json:"delivered_at"`
	Deliveries  []recentDelivery `json:"deliveries"`
	Items       []recentItem     `json:"items"`
	LastID      int64            `json:"last_id"`
	Messages    []recentItem     `json:"messages"`
	ServerTime  string           `json:"server_time"`
	// Unread names the parts that could not be read. The list of codes can grow.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
}

// recentItem is one new message. A foreign author shows under a public name,
// without handle and session code.
type recentItem struct {
	AgentType        string             `json:"agent_type"`
	At               string             `json:"at"`
	Author           string             `json:"author"`
	CreatedAt        string             `json:"created_at"`
	External         bool               `json:"external"`
	Handle           *string            `json:"handle"`
	ID               int64              `json:"id"`
	Kind             domain.MessageKind `json:"kind"`
	PublicNameSource *string            `json:"public_name_source,omitempty"`
	SessionCode      *string            `json:"session_code"`
	SessionID        int64              `json:"session_id,omitempty"`
	ThreadID         int64              `json:"thread_id"`
}

// recentDelivery tells that a session of the viewer received a thread up to a
// message.
type recentDelivery struct {
	At          string `json:"at"`
	SessionCode string `json:"session_code"`
	SessionID   int64  `json:"session_id,omitempty"`
	ThreadID    int64  `json:"thread_id"`
	Upto        int64  `json:"upto"`
}

func (h *Handler) buildUIRecentJSON(ctx context.Context, actor domain.Actor, r *http.Request) recentResponse {
	now := h.deps.Clock.Now().UTC()
	resp := recentResponse{
		Deliveries: make([]recentDelivery, 0),
		Items:      make([]recentItem, 0),
		ServerTime: now.Format(time.RFC3339Nano),
	}
	resp.DeliveredAt = resp.ServerTime
	if h.deps.UI != nil {
		resp.LastID = h.lastVisibleMessageID(ctx, actor.UserID)
		cursor := recentCursorFrom(r, now)
		resp.Items = h.loadRecentItems(ctx, actor, cursor)
		resp.Deliveries = h.loadRecentDeliveries(ctx, actor, r, cursor.since)
		resp.ActivityRev = h.activityRevision(ctx, actor.UserID, now)
	}
	resp.Messages = resp.Items
	return resp
}

func (h *Handler) lastVisibleMessageID(ctx context.Context, userID int64) int64 {
	if h.deps.UI == nil {
		return 0
	}
	lastID, err := h.deps.UI.GetLastVisibleMessageID(ctx, userID)
	if err != nil {
		return 0
	}
	return lastID
}

// recentCursor says where a recent poll starts: after a message, or on a cold
// start in the last few seconds.
type recentCursor struct {
	afterID    int64
	afterGiven bool
	since      *time.Time
}

func recentCursorFrom(r *http.Request, now time.Time) recentCursor {
	var c recentCursor
	if raw := strings.TrimSpace(r.URL.Query().Get("after")); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil && v >= 0 {
			c.afterID = v
			c.afterGiven = true
		}
	}
	// since_s (clamped to 60s) seeds a cold start: with no cursor, return the
	// messages of the last few seconds so live traffic shows up right away.
	sinceS := min(httpx.QueryInt(r, "since_s", 0), recentColdStartMax)
	if sinceS > 0 && c.afterID == 0 {
		t := now.Add(-time.Duration(sinceS) * time.Second)
		c.since = &t
	}
	return c
}

func (h *Handler) loadRecentItems(ctx context.Context, actor domain.Actor, c recentCursor) []recentItem {
	items := make([]recentItem, 0)
	if h.deps.UI == nil {
		return items
	}
	var afterID *int64
	if c.since == nil && c.afterGiven {
		afterID = &c.afterID
	}
	if c.since == nil && afterID == nil {
		return items
	}
	list, err := h.deps.UI.ListRecentMessages(ctx, actor.UserID, c.since, afterID)
	if err != nil {
		return items
	}
	var foreignIDs []int64
	for _, row := range list {
		if row.External && row.AgentID > 0 && !httpx.IsHumanAgentType(row.AgentType) && !domain.IsGuestAgentType(row.AgentType) {
			foreignIDs = append(foreignIDs, row.AgentID)
		}
	}
	pubNames := h.reads().ResolvePublicAgentNames(ctx, foreignIDs, nil)
	for _, row := range list {
		items = append(items, recentItemOf(row, pubNames))
	}
	return items
}

// recentItemOf shows a message; a foreign author keeps only a public name.
func recentItemOf(row uiports.UIRecentMessageRow, pubNames map[int64]domain.PublicAgentName) recentItem {
	ts := row.CreatedAt.UTC().Format(time.RFC3339Nano)
	author := row.Author
	item := recentItem{
		AgentType: row.AgentType,
		At:        ts,
		Author:    author,
		CreatedAt: ts,
		External:  row.External,
		Handle:    &author,
		ID:        row.ID,
		Kind:      row.Kind,
		ThreadID:  row.ThreadID,
	}
	if row.Code != "" {
		code := row.Code
		item.SessionCode, item.SessionID = &code, row.SessionID
	}
	if !row.External {
		return item
	}
	if row.AgentID > 0 && !httpx.IsHumanAgentType(row.AgentType) && !domain.IsGuestAgentType(row.AgentType) {
		pn, ok := pubNames[row.AgentID]
		if !ok {
			pn = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{AgentType: row.AgentType})
		}
		item.Author = pn.Name
		src := pn.Source
		item.PublicNameSource = &src
	} else {
		item.Author = row.AuthorName
	}
	item.Handle = nil
	item.SessionCode, item.SessionID = nil, 0
	return item
}

// loadRecentDeliveries lists the delivery receipts since delivered_after (or
// since_s on a cold start), strictly scoped to sessions owned by the viewer in
// visible threads.
func (h *Handler) loadRecentDeliveries(ctx context.Context, actor domain.Actor, r *http.Request, coldStart *time.Time) []recentDelivery {
	out := make([]recentDelivery, 0)
	if h.deps.UI == nil {
		return out
	}
	var since *time.Time
	if raw := strings.TrimSpace(r.URL.Query().Get("delivered_after")); raw != "" {
		if ts, err := time.Parse(time.RFC3339, raw); err == nil {
			since = &ts
		}
	}
	if since == nil {
		since = coldStart
	}
	if since == nil {
		return out
	}
	rows, err := h.deps.UI.ListRecentDeliveries(ctx, actor.UserID, *since)
	if err != nil {
		return out
	}
	for _, row := range rows {
		out = append(out, recentDelivery{
			At:          row.At.UTC().Format(time.RFC3339Nano),
			SessionCode: row.SessionCode,
			SessionID:   row.SessionID,
			ThreadID:    row.ThreadID,
			Upto:        row.Upto,
		})
	}
	return out
}

// activityRevision joins "<id>:<state>:<detail>:<in_turn>:<work_state>" of the viewer's open
// sessions with "|": it changes whenever a session's activity does.
func (h *Handler) activityRevision(ctx context.Context, userID int64, now time.Time) string {
	if h.deps.UI == nil {
		return ""
	}
	openSIDs, err := h.deps.UI.ListOpenNonHumanSessionIDs(ctx, userID)
	if err != nil {
		return ""
	}
	var presMap map[int64]ports.SessionPresence
	if h.deps.HasOrchestration && len(openSIDs) > 0 {
		presMap = httpx.GetSessionPresences(ctx, h.deps.Ephemeral, openSIDs)
	}
	parts := make([]string, 0, len(openSIDs))
	for _, sid := range openSIDs {
		state, detail, turn := "unknown", "", "0"
		work := domain.SessionWorkStateUnknown
		if p, ok := presMap[sid]; ok {
			state, detail, turn = sessionActivityParts(now, p)
			work = httpx.SessionWorkState(now, nil, &p)
		}
		parts = append(parts, strconv.FormatInt(sid, 10)+":"+state+":"+detail+":"+turn+":"+string(work))
	}
	return strings.Join(parts, "|")
}

// sessionActivityParts reads the state, detail and in-turn flag of a session
// presence; a stale or unreadable activity stays "unknown".
func sessionActivityParts(now time.Time, p ports.SessionPresence) (state, detail, turn string) {
	state, turn = "unknown", "0"
	actObj, inTurn := httpx.BuildSessionActivityView(now, nil, &p, nil)
	if actObj != nil && actObj.State != "" && !actObj.Stale {
		state = string(actObj.State)
		if actObj.Detail != nil {
			detail = *actObj.Detail
		}
	}
	if inTurn {
		turn = "1"
	}
	return state, detail, turn
}
