package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/server/internal/reqcache"
)

var _ contentports.UIDocumentsReadRepository = (*ContentRepo)(nil)

func deckInboxCandidateOrderSQL(userParam string) string {
	return `(t.state = 'open') DESC, EXISTS (
		SELECT 1 FROM thread_participants tp
		JOIN agents pa ON pa.id = tp.agent_id
		WHERE tp.thread_id = t.id
		  AND pa.agent_type = 'human'
		  AND pa.user_id = ` + userParam + `
	) DESC, dt.is_origin DESC, dt.attached_at ASC, dt.thread_id ASC`
}

func (r *ContentRepo) ListHumanSelfAgentIDs(ctx context.Context, userID int64) (map[int64]struct{}, error) {
	rows, err := r.viewerDeckRows(ctx, userID, deckFactSelfAgents, -1, nil, humanSelfAgentsSQL("$1"), userID)
	if err != nil {
		return nil, fmt.Errorf("load human agents for user %d: %w", userID, err)
	}
	defer rows.Close()

	out := make(map[int64]struct{})
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan human agent id: %w", err)
		}
		out[id] = struct{}{}
	}
	return out, rows.Err()
}

// A deck revised in a later round stays listed (#130): only a first draft is left out.
const handedDeckSQL = `NOT (COALESCE(NULLIF(d.state, ''), 'published') = 'draft' AND COALESCE(d.round, 1) <= 1)`

const agentDraftExcludedSQL = `NOT (COALESCE(NULLIF(d.state, ''), 'published') = 'draft' AND COALESCE(d.round, 1) <= 1 AND d.audience = 'agents')`

const deckHasPotentialNewsSQL = `(
	EXISTS (SELECT 1 FROM blocks b WHERE b.deck_id = d.id AND b.id > COALESCE(dr.max_block_id, 0))
	OR EXISTS (SELECT 1 FROM block_versions v JOIN blocks b ON b.id = v.block_id WHERE b.deck_id = d.id AND v.id > COALESCE(dr.max_version_id, 0) AND v.operation <> 'add')
	OR EXISTS (SELECT 1 FROM block_remarks r WHERE r.deck_id = d.id AND r.id > COALESCE(dr.max_remark_id, 0))
)`

const deckHasBlockChoicesSQL = `EXISTS (
	SELECT 1 FROM blocks b
	WHERE b.deck_id = d.id AND b.archived_at IS NULL AND b.panel_id IS NULL AND b.type <> 'section'
	  AND ((b.content_key_id IS NOT NULL AND b.choices IS NOT NULL)
	    OR (b.content_key_id IS NULL AND jsonb_typeof(b.choices) = 'array' AND jsonb_array_length(b.choices) > 0))
)`

// Each filter only skips rows the For you judge always drops, so the judge's result does not change.
// Filed decks stay eligible whenever a newer ready_at or unseen news can bring them back.
func deckInboxScopeWhereParts(scope domain.DeckInboxScope) ([]string, error) {
	switch scope {
	case domain.DeckInboxScopeAll, domain.DeckInboxScopeReader:
		return nil, nil
	case domain.DeckInboxScopeForYou:
		return []string{
			"d.archived_at IS NULL",
			// Same audience rule as the For you judge.
			"d.audience <> 'agents'",
			handedDeckSQL,
			"(COALESCE(NULLIF(d.state, ''), 'published') <> 'reviewed'" +
				" OR (dr.filed_at IS NULL AND dr.dismissed_at IS NOT NULL" +
				" AND (d.reviewed_at IS NULL OR dr.dismissed_at >= d.reviewed_at)" +
				" AND d.answered_round IS DISTINCT FROM COALESCE(d.round, 1)" +
				" AND t.state = 'open'))",
			"(COALESCE(d.nature, 'read') <> 'decide' OR COALESCE(NULLIF(d.state, ''), 'published') = 'draft' OR t.state = 'open')",
			"(dr.filed_at IS NULL" +
				" OR (COALESCE(NULLIF(d.state, ''), 'published') = 'ready' AND d.ready_at IS NOT NULL AND d.ready_at > dr.filed_at)" +
				" OR (COALESCE(NULLIF(d.state, ''), 'published') <> 'draft' AND " + deckHasPotentialNewsSQL + "))",
			"(COALESCE(d.nature, 'read') = 'decide'" +
				" OR COALESCE(NULLIF(d.state, ''), 'published') = 'draft'" +
				" OR dr.opened_at IS NULL" +
				" OR (d.ready_at IS NOT NULL AND dr.opened_at < d.ready_at)" +
				" OR " + deckHasPotentialNewsSQL +
				" OR " + deckHasBlockChoicesSQL + ")",
		}, nil
	}
	return nil, fmt.Errorf("unknown deck inbox scope %q", scope)
}

func deckThreadsStateSQL(oneThread bool) (columns, window string) {
	if !oneThread {
		return `bool_or(t.state = 'open') OVER deck_rows AS any_thread_open,
		       MAX(t.closed_at) FILTER (WHERE t.state = 'closed') OVER deck_rows AS last_thread_closed_at`,
			"WINDOW deck_rows AS (PARTITION BY d.id)"
	}
	seen := "FROM deck_threads dt JOIN threads t ON t.id = dt.thread_id WHERE dt.deck_id = d.id AND " + visibleDeckThreadSQL
	return "EXISTS (SELECT 1 " + seen + " AND t.state = 'open') AS any_thread_open,\n" +
		"(SELECT MAX(t.closed_at) " + seen + " AND t.state = 'closed') AS last_thread_closed_at", ""
}

func (r *ContentRepo) ListDeckInboxRows(ctx context.Context, userID int64, threadID *int64, onlyIDs []int64, scope domain.DeckInboxScope) ([]contentports.DeckInboxQueryRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	args := []any{userID}
	whereParts := []string{visibleDeckThreadSQL}
	if scope != domain.DeckInboxScopeReader {
		whereParts = append(whereParts, "t.state <> 'archived'", agentDraftExcludedSQL)
	}
	scopeParts, err := deckInboxScopeWhereParts(scope)
	if err != nil {
		return nil, fmt.Errorf("query deck inbox rows: %w", err)
	}
	whereParts = append(whereParts, scopeParts...)
	selectPrefix := "SELECT DISTINCT ON (d.id)"
	orderSuffix := "ORDER BY d.id, " + deckInboxCandidateOrderSQL("$1")
	if threadID != nil {
		args = append(args, *threadID)
		whereParts = append(whereParts, fmt.Sprintf("dt.thread_id = $%d", len(args)))
		selectPrefix = "SELECT"
		orderSuffix = ""
	}
	if len(onlyIDs) > 0 {
		args = append(args, onlyIDs)
		whereParts = append(whereParts, fmt.Sprintf("d.id = ANY($%d::bigint[])", len(args)))
	}

	threadColumns, threadWindow := deckThreadsStateSQL(threadID != nil)

	query := fmt.Sprintf(`
		%s d.id, dt.thread_id, t.subject, t.content_key_id, d.thread_id, ot.subject, ot.content_key_id, dt.is_origin, dt.access_mode,
		       d.title, d.nature, d.audience,
		       COALESCE(NULLIF(d.state, ''), 'published'), COALESCE(d.round, 1), d.ready_at, d.question, d.content_key_id, d.answered_round,
		       d.created_at, d.archived_at, dt.pinned_at, dt.pinned_by, d.owner_agent,
		       t.state, t.closed_at,
		       COALESCE(oa.name, ''), COALESCE(oa.agent_type, ''), COALESCE(oa.user_id, om.owner_user_id, 0),
		       COALESCE(NULLIF(ou.display_name, ''), ou.login, ''), COALESCE(cs.role, ''),
		       dr.seen_at, COALESCE(dr.max_block_id, 0), COALESCE(dr.max_remark_id, 0), COALESCE(dr.max_version_id, 0),
		       dr.opened_at, dr.filed_at, dr.filed_comment, dr.dismissed_at,
		       (SELECT COUNT(*) FROM blocks b WHERE b.deck_id = d.id AND b.archived_at IS NULL) AS live_blocks,
		       (SELECT COALESCE(MAX(b.version), 1) FROM blocks b WHERE b.deck_id = d.id AND b.archived_at IS NULL) AS version_max,
		       (
		         EXISTS (SELECT 1 FROM blocks b WHERE b.deck_id = d.id AND b.archived_at IS NULL AND b.status = 'to_redo')
		         OR EXISTS (
		           SELECT 1 FROM block_remarks r
		           JOIN agents ra ON ra.id = r.by_agent
		           WHERE r.deck_id = d.id AND ra.agent_type = 'human' AND r.resolved_at IS NULL
		             AND r.at >= COALESCE(
		               (SELECT MAX(b2.updated_at) FROM blocks b2 WHERE b2.deck_id = d.id AND b2.updated_by <> r.by_agent),
		               '-infinity'::timestamptz
		             )
		         )
		       ) AS waiting_agent,
		       (SELECT MAX(b.updated_at) FROM blocks b WHERE b.deck_id = d.id) AS block_updated_at,
		       (SELECT MAX(r.at) FROM block_remarks r WHERE r.deck_id = d.id) AS remark_at,
		       d.reviewed_at,
		       %s
		FROM deck_threads dt
		JOIN decks d ON d.id = dt.deck_id
		JOIN threads t ON t.id = dt.thread_id
		JOIN threads ot ON ot.id = d.thread_id
		LEFT JOIN agents oa ON oa.id = d.owner_agent
		LEFT JOIN machines om ON om.id = oa.machine_id
		LEFT JOIN users ou ON ou.id = COALESCE(oa.user_id, om.owner_user_id)
		LEFT JOIN sessions cs ON cs.id = d.created_session
		LEFT JOIN deck_reads dr ON dr.deck_id = d.id AND dr.user_id = $1
		WHERE %s
		%s
		%s
	`, selectPrefix, threadColumns, strings.Join(whereParts, " AND "), threadWindow, orderSuffix)

	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query deck inbox rows: %w", err)
	}
	defer rows.Close()

	out := make([]contentports.DeckInboxQueryRow, 0)
	for rows.Next() {
		var (
			row         contentports.DeckInboxQueryRow
			threadKeyID *string
			originKeyID *string
			deckKeyID   *string
		)
		if err := rows.Scan(
			&row.ID, &row.ThreadID, &row.ThreadSubject, &threadKeyID, &row.OriginThreadID, &row.OriginThreadSubject, &originKeyID, &row.IsOrigin, &row.AccessMode,
			&row.Title, &row.Nature, &row.Audience,
			&row.DeckState, &row.Round, &row.ReadyAt, &row.Question, &deckKeyID, &row.AnsweredRound,
			&row.CreatedAt, &row.ArchivedAt, &row.PinnedAt, &row.PinnedBy, &row.OwnerAgent,
			&row.ThreadState, &row.ThreadClosedAt,
			&row.Author, &row.OwnerAgentType, &row.OwnerUserID, &row.OwnerDisplayName, &row.AuthorRole,
			&row.SeenAt, &row.MaxBlockID, &row.MaxRemarkID, &row.MaxVersionID,
			&row.OpenedAt, &row.FiledAt, &row.FiledComment, &row.DismissedAt,
			&row.LiveBlocks, &row.VersionMax, &row.WaitingAgent,
			&row.BlockUpdatedAt, &row.RemarkAt,
			&row.ReviewedAt, &row.AnyThreadOpen, &row.LastThreadClosedAt,
		); err != nil {
			return nil, fmt.Errorf("scan deck inbox row: %w", err)
		}
		if row.ThreadSubject, err = r.crypto.readThreadText(row.ThreadID, "subject", threadKeyID, row.ThreadSubject); err != nil {
			return nil, fmt.Errorf("open thread %d subject: %w", row.ThreadID, err)
		}
		if row.OriginThreadSubject, err = r.crypto.readThreadText(row.OriginThreadID, "subject", originKeyID, row.OriginThreadSubject); err != nil {
			return nil, fmt.Errorf("open origin thread %d subject: %w", row.OriginThreadID, err)
		}
		if row.Title, err = r.crypto.openText("decks", "title", row.OriginThreadID, deckKeyID, row.Title); err != nil {
			return nil, fmt.Errorf("decrypt deck %d inbox title: %w", row.ID, err)
		}
		if row.Question, err = r.crypto.openOptText("decks", "question", row.OriginThreadID, deckKeyID, row.Question); err != nil {
			return nil, fmt.Errorf("decrypt deck %d inbox question: %w", row.ID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deck inbox rows: %w", err)
	}
	r.preloadDeckInboxFacts(ctx, userID, out)
	return out, nil
}

func (r *ContentRepo) ListDeckToReviewBlocks(ctx context.Context, deckIDs []int64) ([]contentports.DeckToReviewBlockRow, error) {
	if len(deckIDs) == 0 {
		return nil, nil
	}
	rows, err := r.deckRows(ctx, deckFactToReview, 0, deckIDs, deckToReviewSQL("$1"), deckIDs)
	if err != nil {
		return nil, fmt.Errorf("query blocks to review: %w", err)
	}
	defer rows.Close()

	out := make([]contentports.DeckToReviewBlockRow, 0)
	for rows.Next() {
		var (
			row           contentports.DeckToReviewBlockRow
			blockThreadID int64
			blockKeyID    *string
			deckThreadID  int64
			deckKeyID     *string
		)
		if err := rows.Scan(
			&row.DeckID, &blockThreadID, &row.BlockType, &row.Status, &row.ChoicesJSON, &blockKeyID,
			&deckThreadID, &row.DeckNature, &row.DeckChoicesJSON, &deckKeyID, &row.Content,
		); err != nil {
			return nil, fmt.Errorf("scan block to review: %w", err)
		}
		if row.ChoicesJSON, err = r.crypto.openOptJSON("blocks", "choices", blockThreadID, blockKeyID, row.ChoicesJSON); err != nil {
			return nil, fmt.Errorf("decrypt deck %d block choices: %w", row.DeckID, err)
		}
		if row.DeckChoicesJSON, err = r.crypto.openOptJSON("decks", "choice", deckThreadID, deckKeyID, row.DeckChoicesJSON); err != nil {
			return nil, fmt.Errorf("decrypt deck %d choices: %w", row.DeckID, err)
		}
		if row.ChoicesJSON != nil && len(domain.ParseDeckChoices(row.ChoicesJSON)) == 0 {
			continue
		}
		if row.Content, err = r.crypto.openOptText("blocks", "content", blockThreadID, blockKeyID, row.Content); err != nil {
			return nil, fmt.Errorf("decrypt deck %d block content: %w", row.DeckID, err)
		}
		if row.Content != nil && !isShortDeckHeading(*row.Content) {
			row.Content = nil
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate blocks to review: %w", err)
	}
	return out, nil
}

func isShortDeckHeading(content string) bool {
	if len(content) > 4096 {
		return false
	}
	return strings.HasPrefix(strings.TrimLeft(content, " \t\n\v\f\r\u00a0"), "#")
}

func (r *ContentRepo) ListDeckNewsRefs(ctx context.Context, userID int64, deckIDs []int64) ([]contentports.DeckNewsRef, error) {
	if len(deckIDs) == 0 {
		return nil, nil
	}
	rows, err := r.viewerDeckRows(ctx, userID, deckFactNews, 2, deckIDs, deckNewsSQL("$1", "$2", "$3", "$4", "$5"),
		userID, deckIDs, string(contentports.DeckNewsAdd), string(contentports.DeckNewsMod), string(contentports.DeckNewsRemark))
	if err != nil {
		return nil, fmt.Errorf("query deck news refs: %w", err)
	}
	defer rows.Close()

	out := make([]contentports.DeckNewsRef, 0)
	for rows.Next() {
		var ref contentports.DeckNewsRef
		if err := rows.Scan(&ref.Kind, &ref.BlockID, &ref.DeckID, &ref.ActorAgentID, &ref.IsHuman); err != nil {
			return nil, fmt.Errorf("scan deck news ref: %w", err)
		}
		out = append(out, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deck news refs: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) ListDeckPreviewBlocks(ctx context.Context, deckIDs []int64) ([]contentports.DeckPreviewBlockRow, error) {
	if len(deckIDs) == 0 {
		return nil, nil
	}
	if facts := reqcache.DeckInboxFrom(ctx); facts != nil && facts.Loaded && deckFactsCover(facts, deckIDs) {
		return r.listDeckPreviewBlocksFromCache(facts, deckIDs)
	}
	rows, err := r.queryDeckRows(ctx, deckPreviewSQL("$1"), deckIDs)
	if err != nil {
		return nil, fmt.Errorf("query deck previews: %w", err)
	}
	defer rows.Close()

	out := make([]contentports.DeckPreviewBlockRow, 0)
	for rows.Next() {
		var (
			row           contentports.DeckPreviewBlockRow
			blockThreadID int64
			rawContent    *string
			blockKeyID    *string
		)
		if err := rows.Scan(&row.DeckID, &blockThreadID, &row.BlockType, &rawContent, &blockKeyID, &row.AttachmentID, &row.AttachmentThreadID, &row.AttachmentName, &row.AttachmentContentType, &row.AttachmentContentKeyID); err != nil {
			return nil, fmt.Errorf("scan deck preview block: %w", err)
		}
		if row.BlockType == "text" && rawContent != nil {
			plain, err := r.crypto.openText("blocks", "content", blockThreadID, blockKeyID, *rawContent)
			if err != nil {
				return nil, fmt.Errorf("decrypt deck %d preview content: %w", row.DeckID, err)
			}
			row.Content = domain.TruncateRunes(plain, 2048)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deck preview blocks: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) listDeckPreviewBlocksFromCache(facts *reqcache.DeckInboxFacts, deckIDs []int64) ([]contentports.DeckPreviewBlockRow, error) {
	ordered := slices.Clone(deckIDs)
	slices.Sort(ordered)
	ordered = slices.Compact(ordered)
	var missing []int64
	for _, id := range ordered {
		if _, ok := facts.PreviewBlocks[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		if err := r.cachePreviewBlocksFromTurnRows(facts, missing); err != nil {
			return nil, err
		}
	}
	out := make([]contentports.DeckPreviewBlockRow, 0)
	for _, id := range ordered {
		out = append(out, facts.PreviewBlocks[id]...)
	}
	return out, nil
}

func (r *ContentRepo) cachePreviewBlocksFromTurnRows(facts *reqcache.DeckInboxFacts, missing []int64) error {
	rows, ok := loadedDeckRows(facts, deckFactTurnBlocks, turnColDeckID, missing)
	if !ok {
		return fmt.Errorf("deck inbox cache missing turn blocks for previews")
	}
	previewByDeck := make(map[int64][]contentports.DeckPreviewBlockRow, len(missing))
	for _, id := range missing {
		previewByDeck[id] = nil
	}
	for _, raw := range rows.rows {
		row, err := r.decodePreviewFromTurnRaw(raw)
		if err != nil {
			return err
		}
		previewByDeck[row.DeckID] = append(previewByDeck[row.DeckID], row)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if facts.PreviewBlocks == nil {
		facts.PreviewBlocks = make(map[int64][]contentports.DeckPreviewBlockRow, len(missing))
	}
	for _, id := range missing {
		facts.PreviewBlocks[id] = previewByDeck[id]
	}
	return nil
}

func (r *ContentRepo) decodePreviewFromTurnRaw(raw []json.RawMessage) (contentports.DeckPreviewBlockRow, error) {
	var (
		row           contentports.DeckPreviewBlockRow
		blockThreadID int64
		rawContent    *string
		blockKeyID    *string
	)
	pairs := []struct {
		col int
		dst any
	}{
		{turnColDeckID, &row.DeckID},
		{turnColThreadID, &blockThreadID},
		{turnColType, &row.BlockType},
		{turnColContent, &rawContent},
		{turnColBlockKeyID, &blockKeyID},
		{turnColAttachmentID, &row.AttachmentID},
		{turnColAttThreadID, &row.AttachmentThreadID},
		{turnColAttName, &row.AttachmentName},
		{turnColAttType, &row.AttachmentContentType},
		{turnColAttKeyID, &row.AttachmentContentKeyID},
	}
	for _, p := range pairs {
		if err := scanJSONColumn(raw[p.col], p.dst); err != nil {
			return row, fmt.Errorf("decode cached preview col %d: %w", p.col, err)
		}
	}
	if row.BlockType == "text" && rawContent != nil {
		plain, err := r.crypto.openText("blocks", "content", blockThreadID, blockKeyID, *rawContent)
		if err != nil {
			return row, fmt.Errorf("decrypt deck %d preview content: %w", row.DeckID, err)
		}
		row.Content = domain.TruncateRunes(plain, 2048)
	}
	return row, nil
}

func (r *ContentRepo) ListAttachmentParentDecks(ctx context.Context, attachmentIDs []int64) (map[int64]contentports.AttachmentDeckInfo, error) {
	out := make(map[int64]contentports.AttachmentDeckInfo, len(attachmentIDs))
	if len(attachmentIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (b.attachment_id)
		       b.attachment_id, d.id, d.thread_id, d.title, d.content_key_id
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		WHERE b.attachment_id = ANY($1::bigint[])
		  AND b.archived_at IS NULL
		ORDER BY b.attachment_id ASC, b.id ASC
	`, attachmentIDs)
	if err != nil {
		return nil, fmt.Errorf("query attachment parent decks: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			attID        int64
			deckThreadID int64
			deckKeyID    *string
			info         contentports.AttachmentDeckInfo
		)
		if err := rows.Scan(&attID, &info.DeckID, &deckThreadID, &info.DocumentTitle, &deckKeyID); err != nil {
			return nil, fmt.Errorf("scan attachment parent deck: %w", err)
		}
		if info.DocumentTitle, err = r.crypto.openText("decks", "title", deckThreadID, deckKeyID, info.DocumentTitle); err != nil {
			return nil, fmt.Errorf("decrypt parent deck %d title: %w", info.DeckID, err)
		}
		out[attID] = info
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate attachment parent decks: %w", err)
	}
	return out, nil
}

func humanSelfAgentsSQL(userParam string) string {
	return `SELECT id FROM agents WHERE user_id = ` + userParam + ` AND agent_type = 'human'`
}

// Reads content only to recognise a heading of a block that predates per-panel choices.
// Two NOT EXISTS rather than one with an OR, which would rule out the indexes.
func deckToReviewSQL(idsParam string) string {
	return `
		SELECT b.deck_id, b.thread_id, b.type, b.status, b.choices, b.content_key_id,
		       d.thread_id, d.nature, d.choice, d.content_key_id,
		       CASE
		         WHEN b.type = 'text' AND b.choices IS NULL AND d.nature = 'decide'
		         THEN b.content
		       END
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		WHERE b.deck_id = ANY(` + idsParam + `::bigint[])
		  AND b.archived_at IS NULL
		  AND (
		    (b.content_key_id IS NOT NULL AND b.choices IS NOT NULL)
		    OR (b.content_key_id IS NULL AND jsonb_array_length(b.choices) > 0)
		    OR (b.choices IS NULL AND d.nature = 'decide')
		  )
		  AND COALESCE(b.status, '') IN ('', 'to_review', 'a_voir')
		  AND NOT EXISTS (
		    SELECT 1 FROM block_remarks r
		    JOIN agents a ON a.id = r.by_agent
		    WHERE a.agent_type = 'human' AND r.block_id = b.id
		  )
		  AND NOT EXISTS (
		    SELECT 1 FROM blocks c
		    JOIN block_remarks r ON r.block_id = c.id
		    JOIN agents a ON a.id = r.by_agent
		    WHERE a.agent_type = 'human' AND c.panel_id = b.id
		  )
	`
}

func deckNewsSQL(userParam, idsParam, addKind, modKind, remarkKind string) string {
	return `
		SELECT ` + addKind + `::text AS kind, b.id AS block_id, b.deck_id, b.created_by AS actor_agent_id, FALSE AS is_human
		FROM blocks b
		LEFT JOIN deck_reads dr ON dr.deck_id = b.deck_id AND dr.user_id = ` + userParam + `
		WHERE b.deck_id = ANY(` + idsParam + `::bigint[])
		  AND b.id > COALESCE(dr.max_block_id, 0)
		UNION ALL
		SELECT ` + modKind + `::text AS kind, v.block_id, b.deck_id, v.by_agent AS actor_agent_id, FALSE AS is_human
		FROM block_versions v
		JOIN blocks b ON b.id = v.block_id
		LEFT JOIN deck_reads dr ON dr.deck_id = b.deck_id AND dr.user_id = ` + userParam + `
		WHERE b.deck_id = ANY(` + idsParam + `::bigint[])
		  AND v.id > COALESCE(dr.max_version_id, 0)
		  AND v.operation <> 'add'
		UNION ALL
		SELECT ` + remarkKind + `::text AS kind, 0::bigint AS block_id, r.deck_id, r.by_agent AS actor_agent_id, (a.agent_type = 'human') AS is_human
		FROM block_remarks r
		JOIN agents a ON a.id = r.by_agent
		LEFT JOIN deck_reads dr ON dr.deck_id = r.deck_id AND dr.user_id = ` + userParam + `
		WHERE r.deck_id = ANY(` + idsParam + `::bigint[])
		  AND r.id > COALESCE(dr.max_remark_id, 0)
	`
}

func deckPreviewSQL(idsParam string) string {
	return `
		SELECT b.deck_id, b.thread_id, b.type,
		       CASE WHEN b.type = 'text' THEN b.content END,
		       b.content_key_id,
		       b.attachment_id, COALESCE(a.thread_id, 0), COALESCE(a.name, ''), COALESCE(a.content_type, ''), a.content_key_id
		FROM blocks b
		LEFT JOIN attachments a ON a.id = b.attachment_id
		WHERE b.deck_id = ANY(` + idsParam + `::bigint[])
		  AND b.archived_at IS NULL
		ORDER BY b.deck_id ASC, b.position ASC, b.id ASC
	`
}
