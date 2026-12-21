package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

// GetSessionMinuteDetail loads the activity minutes and the handoff and sleep
// events of one session over [from, to). Found is false when the session is not
// the owner's.
func (r *SessionRepo) GetSessionMinuteDetail(
	ctx context.Context,
	ownerUserID, sessionID int64,
	from, to time.Time,
) (sessionports.SessionMinuteDetail, error) {
	var out sessionports.SessionMinuteDetail
	q := QuerierFromContext(ctx, r.pool)
	var tier string
	err := q.QueryRow(ctx, `
		SELECT s.id, COALESCE(s.code, ''), COALESCE(s.role, ''),
		       COALESCE(NULLIF(s.adapter, ''), a.agent_type), s.model,
		       COALESCE(NULLIF(ta.billing_tier_override, ''), COALESCE(ta.billing_tier, '')),
		       COALESCE(ta.label, ''), s.started_at, s.ended_at
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
		WHERE s.id = $1 AND m.owner_user_id = $2 AND a.agent_type NOT IN ('human', 'humain')
	`, sessionID, ownerUserID).Scan(
		&out.Session.ID, &out.Session.Code, &out.Session.Role, &out.Session.Tool, &out.Session.Model,
		&tier, &out.Session.AccountLabel, &out.Session.StartedAt, &out.Session.EndedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, nil
		}
		return out, fmt.Errorf("get session for minute detail: %w", err)
	}
	out.Found = true
	out.Session.BillingTier = domain.BillingTier(tier)

	minutes, err := q.Query(ctx, `
		SELECT minute, working_seconds, reasoning, input_tokens, output_tokens, cache_read_tokens,
		       cache_write_tokens, requests
		FROM activity_minutes
		WHERE session_id = $1 AND minute >= $2 AND minute < $3
		ORDER BY minute
	`, sessionID, from.UTC(), to.UTC())
	if err != nil {
		return out, fmt.Errorf("list session minutes: %w", err)
	}
	defer minutes.Close()
	for minutes.Next() {
		var m sessionports.SessionMinuteRow
		if err := minutes.Scan(&m.Minute, &m.WorkingSeconds, &m.Reasoning, &m.Input, &m.Output, &m.CacheRead, &m.CacheWrite, &m.Requests); err != nil {
			return out, fmt.Errorf("scan session minute: %w", err)
		}
		m.Minute = m.Minute.UTC()
		out.Minutes = append(out.Minutes, m)
	}
	if err := minutes.Err(); err != nil {
		return out, fmt.Errorf("iterate session minutes: %w", err)
	}

	events, err := q.Query(ctx, `
		SELECT id, trigger_kind, state, requested_at, done_at, abandoned_at, successor_session_id
		FROM handoffs
		WHERE session_id = $1 AND owner_user_id = $2
		ORDER BY requested_at, id
	`, sessionID, ownerUserID)
	if err != nil {
		return out, fmt.Errorf("list session handoff events: %w", err)
	}
	defer events.Close()
	for events.Next() {
		var (
			id              int64
			trigger, state  string
			requested       time.Time
			done, abandoned *time.Time
			successor       *int64
		)
		if err := events.Scan(&id, &trigger, &state, &requested, &done, &abandoned, &successor); err != nil {
			return out, fmt.Errorf("scan session handoff event: %w", err)
		}
		out.Events = append(out.Events, handoffMinuteEvents(id, trigger, requested, done, abandoned, successor)...)
	}
	if err := events.Err(); err != nil {
		return out, fmt.Errorf("iterate session handoff events: %w", err)
	}
	return out, nil
}

// handoffMinuteEvents maps one handoff row to the events it put on the session's
// timeline: a handoff leaves at its completion or fails when abandoned; a warm
// hibernation sleeps when requested and wakes when it completes.
func handoffMinuteEvents(id int64, trigger string, requested time.Time, done, abandoned *time.Time, successor *int64) []sessionports.SessionHandoffEventRow {
	ev := func(kind string, at time.Time, target *int64) sessionports.SessionHandoffEventRow {
		return sessionports.SessionHandoffEventRow{HandoffID: id, Kind: kind, At: at.UTC(), TargetSessionID: target}
	}
	if trigger == string(domain.HandoffTriggerHibernate) {
		out := []sessionports.SessionHandoffEventRow{ev("hibernate", requested, nil)}
		if done != nil {
			out = append(out, ev("wake", *done, successor))
		}
		return out
	}
	switch {
	case done != nil:
		return []sessionports.SessionHandoffEventRow{ev("handoff_out", *done, successor)}
	case abandoned != nil:
		return []sessionports.SessionHandoffEventRow{ev("handoff_failed", *abandoned, nil)}
	}
	return nil
}
