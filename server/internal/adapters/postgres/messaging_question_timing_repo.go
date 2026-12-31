package postgres

import (
	"context"
	"fmt"
	"odea/server/internal/domain"
	"time"
)

func (r *MessagingRepo) CountOpenQuestionTiming(ctx context.Context, threadID, sessionID int64, now, expiredSince time.Time, replaces []int64) (domain.QuestionOpenCounts, error) {
	var counts domain.QuestionOpenCounts
	if replaces == nil {
		replaces = []int64{}
	}
	querier := QuerierFromContext(ctx, r.pool)
	err := querier.QueryRow(ctx, `
		SELECT
		  COUNT(*) FILTER (WHERE m.author_session = $2 AND m.expires_at IS NOT NULL),
		  COUNT(*) FILTER (WHERE m.thread_id = $1 AND m.expires_at IS NOT NULL),
		  COUNT(*) FILTER (WHERE m.author_session = $2 AND m.urgency = 'blocking'),
		  COALESCE(MIN(m.id) FILTER (WHERE m.author_session = $2 AND m.expires_at IS NOT NULL), 0),
		  COALESCE(MIN(m.id) FILTER (WHERE m.thread_id = $1 AND m.expires_at IS NOT NULL), 0),
		  COALESCE(MIN(m.id) FILTER (WHERE m.author_session = $2 AND m.urgency = 'blocking'), 0)
		FROM messages m
		WHERE m.kind = 'request'
		  AND m.deleted_at IS NULL
		  AND m.withdrawn_at IS NULL
		  AND m.archived_at IS NULL
		  AND NOT (m.id = ANY($4::bigint[]))
		  AND (m.thread_id = $1 OR m.author_session = $2)
		  AND (m.expires_at IS NOT NULL OR m.urgency = 'blocking')
		  AND (m.expires_at IS NULL OR m.expires_at > $5)
		  AND EXISTS (
		      SELECT 1 FROM request_statuses rs
		      WHERE rs.message_id = m.id AND `+openRequestRowSQL("m", "rs")+`
		  )
	`, threadID, sessionID, replaces, now).Scan(
		&counts.TimedInSession, &counts.TimedInThread, &counts.BlockingInSession,
		&counts.FirstTimedInSession, &counts.FirstTimedInThread, &counts.FirstBlockingInSession,
	)
	if err != nil {
		return counts, fmt.Errorf("count open timed questions of session %d in thread %d: %w", sessionID, threadID, err)
	}
	err = querier.QueryRow(ctx, `
		WITH RECURSIVE `+relaunchAncestorsCTE("lin", "SELECT $1::bigint")+`
		SELECT COUNT(*) FROM messages m
		WHERE m.kind = 'request' AND m.expired_at >= $2 AND m.author_session IN (SELECT sid FROM lin)
	`, sessionID, expiredSince).Scan(&counts.ExpiredInWindow)
	if err != nil {
		return counts, fmt.Errorf("count expired questions of session %d: %w", sessionID, err)
	}
	return counts, nil
}
