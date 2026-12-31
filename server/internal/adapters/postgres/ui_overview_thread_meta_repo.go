package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"odea/server/internal/domain"
	"time"

	uiports "odea/server/internal/ports/ui"
)

// loadOverviewThreadMetaSQL reads in one round-trip, for the threads in $1, what
// the Network overview shows of a thread besides its messages (#1435):
// message totals, open or hibernated session participants, human members, the
// next active wakeup and the active guest count.
const loadOverviewThreadMetaSQL = `
SELECT
	COALESCE((
		SELECT json_agg(json_build_object('thread_id', t.thread_id, 'count', t.cnt))
		FROM (
			SELECT thread_id, COUNT(*) AS cnt
			FROM messages
			WHERE thread_id = ANY($1::bigint[]) AND kind != 'system' AND deleted_at IS NULL AND archived_at IS NULL
			GROUP BY thread_id
		) t
	), '[]'::json),
	COALESCE((
		SELECT json_agg(json_build_object('thread_id', tp.thread_id, 'session_code', s.code, 'session_id', s.id)
		                ORDER BY tp.thread_id ASC, s.id ASC)
		FROM thread_participants tp
		JOIN sessions s ON s.id = tp.session_id
		WHERE tp.thread_id = ANY($1::bigint[])
		  AND (s.ended_at IS NULL OR EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state = 'hibernated'))
	), '[]'::json),
	COALESCE((
		SELECT json_agg(json_build_object(
			'thread_id', tp.thread_id,
			'agent_id', a.id,
			'agent_name', a.name,
			'user_id', COALESCE(a.user_id, 0),
			'display_name', COALESCE(NULLIF(hu.display_name, ''), hu.login, a.name)
		) ORDER BY tp.thread_id ASC, a.id ASC)
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users hu ON hu.id = a.user_id
		WHERE tp.thread_id = ANY($1::bigint[]) AND a.agent_type = 'human'
	), '[]'::json),
	COALESCE((
		SELECT json_agg(json_build_object(
			'thread_id', w.thread_id, 'at', w.next_fire_at, 'body', w.body, 'content_key_id', w.content_key_id, 'recurring', w.recurring))
		FROM (
			SELECT DISTINCT ON (thread_id) thread_id, next_fire_at, body, content_key_id,
			       (interval_seconds IS NOT NULL OR days IS NOT NULL) AS recurring
			FROM wakeups
			WHERE thread_id = ANY($1::bigint[]) AND state = 'active' AND next_fire_at IS NOT NULL
			ORDER BY thread_id, next_fire_at ASC, id ASC
		) w
	), '[]'::json),
	COALESCE((
		SELECT json_agg(json_build_object('thread_id', g.thread_id, 'count', g.cnt))
		FROM (
			SELECT thread_id, COUNT(*) AS cnt
			FROM gateways
			WHERE thread_id = ANY($1::bigint[]) AND revoked_at IS NULL AND expires_at > now() AND activated_at IS NOT NULL
			GROUP BY thread_id
		) g
	), '[]'::json)
`

type overviewThreadCountRow struct {
	ThreadID int64 `json:"thread_id"`
	Count    int   `json:"count"`
}

type overviewThreadWakeupJSONRow struct {
	ThreadID     int64     `json:"thread_id"`
	At           time.Time `json:"at"`
	Body         string    `json:"body"`
	ContentKeyID *string   `json:"content_key_id"`
	Recurring    bool      `json:"recurring"`
}

// LoadOverviewThreadMeta reads the totals, participants, human members, next
// wakeups and guest counts of threadIDs in one round-trip.
func (r *UIRepo) LoadOverviewThreadMeta(ctx context.Context, threadIDs []int64) (uiports.UIOverviewThreadMeta, error) {
	meta := uiports.UIOverviewThreadMeta{
		Totals:      make(map[int64]int, len(threadIDs)),
		Wakeups:     make(map[int64]uiports.UIOverviewThreadWakeupRow, len(threadIDs)),
		GuestCounts: make(map[int64]int, len(threadIDs)),
	}
	if len(threadIDs) == 0 {
		return meta, nil
	}
	var totalsJSON, participantsJSON, membersJSON, wakeupsJSON, guestsJSON []byte
	if err := r.q(ctx).QueryRow(ctx, loadOverviewThreadMetaSQL, threadIDs).Scan(
		&totalsJSON, &participantsJSON, &membersJSON, &wakeupsJSON, &guestsJSON,
	); err != nil {
		return meta, fmt.Errorf("load overview thread meta: %w", err)
	}
	var totals, guests []overviewThreadCountRow
	var participants []struct {
		ThreadID    int64  `json:"thread_id"`
		SessionCode string `json:"session_code"`
		SessionID   int64  `json:"session_id"`
	}
	var members []struct {
		ThreadID    int64  `json:"thread_id"`
		AgentID     int64  `json:"agent_id"`
		AgentName   string `json:"agent_name"`
		UserID      int64  `json:"user_id"`
		DisplayName string `json:"display_name"`
	}
	var wakeups []overviewThreadWakeupJSONRow
	for _, d := range []struct {
		raw []byte
		dst any
	}{{totalsJSON, &totals}, {participantsJSON, &participants}, {membersJSON, &members}, {wakeupsJSON, &wakeups}, {guestsJSON, &guests}} {
		if err := json.Unmarshal(d.raw, d.dst); err != nil {
			return meta, fmt.Errorf("decode overview thread meta: %w", err)
		}
	}
	for _, t := range totals {
		meta.Totals[t.ThreadID] = t.Count
	}
	for _, p := range participants {
		meta.Participants = append(meta.Participants, uiports.UIOverviewThreadParticipantRow{ThreadID: p.ThreadID, SessionCode: p.SessionCode, SessionID: p.SessionID})
	}
	for _, m := range members {
		meta.HumanMembers = append(meta.HumanMembers, uiports.UIOverviewHumanMemberRow{
			ThreadID: m.ThreadID, AgentID: m.AgentID, Handle: domain.FormatHumanHandle(m.AgentName), UserID: m.UserID, DisplayName: m.DisplayName,
		})
	}
	for _, item := range wakeups {
		plainBody, openErr := r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", item.ThreadID), item.ContentKeyID, item.Body)
		if openErr != nil {
			return meta, fmt.Errorf("open thread %d wakeup body: %w", item.ThreadID, openErr)
		}
		meta.Wakeups[item.ThreadID] = uiports.UIOverviewThreadWakeupRow{At: item.At, Body: plainBody, Recurring: item.Recurring}
	}
	for _, g := range guests {
		meta.GuestCounts[g.ThreadID] = g.Count
	}
	return meta, nil
}
