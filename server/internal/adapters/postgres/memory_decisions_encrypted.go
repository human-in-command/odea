package postgres

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

const encryptedDecisionsBatchMin = 64
const encryptedDecisionsBatchMax = 200

const memoryDecisionsViewerScopeSQL = `
	(t.owner_user_id = $1
	 OR t.team_id IN (SELECT team_id FROM team_members WHERE user_id = $1)
	 OR EXISTS (
	     SELECT 1 FROM thread_participants p
	     JOIN agents pa ON pa.id = p.agent_id
	     LEFT JOIN machines pm ON pm.id = pa.machine_id
	     WHERE p.thread_id = t.id AND (pa.id = $2 OR pa.user_id = $1 OR pm.owner_user_id = $1)))`

func (r *MemoryDecisionsRepo) loadDecisionTenantScopes(ctx context.Context, f memoryports.DecisionFilter) ([]searchTenantScope, error) {
	var q strings.Builder
	args := []any{f.ViewerUserID, f.ViewerAgentID}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	q.WriteString(`SELECT DISTINCT COALESCE(t.owner_user_id, 0), COALESCE(t.team_id, 0) FROM threads t WHERE `)
	q.WriteString(memoryDecisionsViewerScopeSQL)
	if f.ThreadID > 0 {
		q.WriteString(" AND t.id = " + arg(f.ThreadID))
	}
	if f.ExcludeThreadID > 0 {
		q.WriteString(" AND t.id <> " + arg(f.ExcludeThreadID))
	}
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, q.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("load decision tenant scopes: %w", err)
	}
	defer rows.Close()
	var scopes []searchTenantScope
	for rows.Next() {
		var s searchTenantScope
		if err := rows.Scan(&s.ownerUserID, &s.teamID); err != nil {
			return nil, fmt.Errorf("scan decision tenant scope: %w", err)
		}
		scopes = append(scopes, s)
	}
	return scopes, rows.Err()
}

func memoryEncryptedDecisionsQuery(f memoryports.DecisionFilter, lookups []searchMarkLookup, batchLimit int) (string, []any) {
	args := []any{f.ViewerUserID, f.ViewerAgentID}
	firstLookupArg := len(args) + 1
	args = append(args, searchMarkLookupArgs(lookups)...)
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	cardHits := searchMarkHitsSQL("messages", "thread_id", `
		  AND hit.kind = 'request' AND hit.answered_at IS NOT NULL AND hit.withdrawn_at IS NULL
		  AND hit.deleted_at IS NULL AND hit.archived_at IS NULL`, firstLookupArg, len(lookups))
	regHits := searchMarkHitsSQL("decisions", "thread_id", `
		  AND hit.kind = 'decision'`, firstLookupArg, len(lookups))

	var q strings.Builder
	q.WriteString(`
	SELECT c.source, c.id, c.thread_id, c.at, c.message_id, c.question, c.options,
	       c.answer_options, c.answer_text, c.answered_by_type, c.said_by_human, c.auto_status,
	       c.content_key_id,
	       t.scope, COALESCE(t.owner_user_id, 0),
	       s.repository_id, COALESCE(s.repo_remote, ''), COALESCE(s.repo_root, ''), COALESCE(s.cwd, ''),
	       COALESCE(spa.repo, ''), COALESCE(spa.machine_id, 0), COALESCE(spm.owner_user_id, 0)
	FROM (
	    SELECT 'card'::text AS source, m.id, m.thread_id, m.answered_at AS at, m.id AS message_id,
	           m.content AS question, m.options, m.answer_options, m.answer_text,
	           COALESCE(ab.agent_type, '') AS answered_by_type, FALSE AS said_by_human,
	           m.author_session AS session_id,
	           COALESCE((SELECT aa.status FROM auto_answers aa WHERE aa.message_id = m.id), '') AS auto_status,
	           m.content_key_id
	    FROM ` + cardHits + `
	    JOIN threads mt ON mt.id = h.thread_id
	      AND COALESCE(mt.owner_user_id, 0) = h.owner_user_id AND COALESCE(mt.team_id, 0) = h.team_id
	    JOIN messages m ON m.id = h.id
	    LEFT JOIN agents ab ON ab.id = m.answered_by
	    UNION ALL
	    SELECT 'register', d.id, d.thread_id, d.created_at, COALESCE(d.message_id, 0),
	           d.text, NULL, NULL, NULL, '', d.said_by_human, d.session_id, '',
	           d.content_key_id
	    FROM ` + regHits + `
	    JOIN threads dt ON dt.id = h.thread_id
	      AND COALESCE(dt.owner_user_id, 0) = h.owner_user_id AND COALESCE(dt.team_id, 0) = h.team_id
	    JOIN decisions d ON d.id = h.id
	) c
	JOIN threads t ON t.id = c.thread_id
	LEFT JOIN sessions s ON s.id = c.session_id
	LEFT JOIN agents spa ON spa.id = s.agent_id
	LEFT JOIN machines spm ON spm.id = spa.machine_id
	WHERE ` + memoryDecisionsViewerScopeSQL)
	if f.ThreadID > 0 {
		q.WriteString(" AND c.thread_id = " + arg(f.ThreadID))
	}
	if f.ExcludeThreadID > 0 {
		q.WriteString(" AND c.thread_id <> " + arg(f.ExcludeThreadID))
	}
	if f.Before != nil {
		q.WriteString(" AND date_trunc('milliseconds', c.at) <= " + arg(f.Before.At.Truncate(time.Millisecond)))
	}
	if f.After != nil {
		q.WriteString(" AND (date_trunc('milliseconds', c.at), c.id, c.source) < (" +
			arg(f.After.At.Truncate(time.Millisecond)) + "::timestamptz, " + arg(f.After.ID) + "::bigint, " +
			arg(string(f.After.Source)) + "::text)")
	}
	q.WriteString(" ORDER BY date_trunc('milliseconds', c.at) DESC, c.id DESC, c.source DESC LIMIT " + arg(batchLimit))
	return q.String(), args
}

func appendVerifiedDecisions(
	ctx context.Context,
	batch []memoryports.DecisionRecord,
	terms []domain.MemorySearchTerm,
	verified []memoryports.DecisionRecord,
	limit int,
) ([]memoryports.DecisionRecord, bool, error) {
	for _, rec := range batch {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		if !decisionRecordMatchesTerms(rec, terms) {
			continue
		}
		verified = append(verified, rec)
		if len(verified) >= limit {
			return verified, true, nil
		}
	}
	return verified, false, nil
}

func (r *MemoryDecisionsRepo) listEncryptedDecisionRecords(ctx context.Context, f memoryports.DecisionFilter) ([]memoryports.DecisionRecord, error) {
	if len(r.secretKeys.Keys) == 0 || len(f.Terms) == 0 || f.Limit <= 0 {
		return nil, nil
	}
	scopes, err := r.loadDecisionTenantScopes(ctx, f)
	if err != nil {
		return nil, err
	}
	lookups, err := buildSearchMarkLookups(r.secretKeys, scopes, f.Terms)
	if err != nil || len(lookups) == 0 {
		return nil, err
	}
	batchLimit := min(max(f.Limit, encryptedDecisionsBatchMin), encryptedDecisionsBatchMax)
	cur := f
	var verified []memoryports.DecisionRecord
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		query, args := memoryEncryptedDecisionsQuery(cur, lookups, batchLimit)
		batch, err := r.queryDecisionRecords(ctx, f.ViewerUserID, query, args...)
		if err != nil {
			return nil, err
		}
		var reachedLimit bool
		verified, reachedLimit, err = appendVerifiedDecisions(ctx, batch, f.Terms, verified, f.Limit)
		if err != nil || reachedLimit || len(batch) < batchLimit {
			return verified, err
		}
		cur.After = decisionRecordKey(batch[len(batch)-1])
	}
}

func decisionRecordMatchesTerms(rec memoryports.DecisionRecord, terms []domain.MemorySearchTerm) bool {
	if rec.Register != nil {
		return domain.MatchMemorySearchTerms(rec.Register.Text, terms)
	}
	if rec.Card != nil {
		text := domain.AnsweredCardSearchText(rec.Card.Question, rec.Card.AnswerText, rec.Card.Options, rec.Card.AnswerOptions)
		return domain.MatchMemorySearchTerms(text, terms)
	}
	return false
}

func decisionRecordKey(rec memoryports.DecisionRecord) *memoryports.DecisionKey {
	if rec.Card != nil {
		var at time.Time
		if rec.Card.AnsweredAt != nil {
			at = *rec.Card.AnsweredAt
		}
		return &memoryports.DecisionKey{At: at, ID: rec.Card.MessageID, Source: domain.MemoryDecisionSourceCard}
	}
	return &memoryports.DecisionKey{At: rec.Register.At, ID: rec.Register.ID, Source: domain.MemoryDecisionSourceRegister}
}

func mergeDecisionRecords(plain, encrypted []memoryports.DecisionRecord, limit int) []memoryports.DecisionRecord {
	if len(encrypted) == 0 {
		return plain
	}
	if len(plain) == 0 {
		if len(encrypted) > limit {
			return encrypted[:limit]
		}
		return encrypted
	}
	merged := make([]memoryports.DecisionRecord, 0, len(plain)+len(encrypted))
	merged = append(merged, plain...)
	merged = append(merged, encrypted...)
	slices.SortStableFunc(merged, func(a, b memoryports.DecisionRecord) int {
		ka, kb := decisionRecordKey(a), decisionRecordKey(b)
		return cmp.Or(
			cmp.Compare(kb.At.Truncate(time.Millisecond).UnixMilli(), ka.At.Truncate(time.Millisecond).UnixMilli()),
			cmp.Compare(kb.ID, ka.ID),
			cmp.Compare(kb.Source, ka.Source),
		)
	})
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return merged
}
