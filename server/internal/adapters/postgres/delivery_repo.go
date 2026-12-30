package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

var undeliveredMessagesSQL = `
		SELECT m.id, m.thread_id, th.subject, th.content_key_id, m.kind, m.content, m.created_at,
		       COALESCE(aa.id, 0),
		       COALESCE(am.name, ''),
		       COALESCE(aa.name, ''),
		       COALESCE(aa.agent_type, ''),
		       COALESCE(aa.repo, ''),
		       COALESCE(asess.role, ''),
		       COALESCE(asess.code, ''),
		       COALESCE(aa.user_id, am.owner_user_id, 0),
		       COALESCE(NULLIF(au.display_name, ''), au.login, ''),
		       EXISTS (
		           SELECT 1 FROM request_statuses rs
		           WHERE rs.message_id = m.id
		             AND rs.agent_id = $1
		             AND (rs.session_id IS NULL OR rs.session_id = $2)
		       ) AS request_for_me,
		       COALESCE(m.caused_by_agent, 0),
		       COALESCE(m.event, ''),
		       m.event_data,
		       m.content_key_id,
		       CASE WHEN m.reply_to IS NOT NULL AND NOT m.reply_to_defaulted THEN m.reply_to ELSE 0 END,
		       COALESCE(
		           NOT m.reply_to_defaulted
		           AND parent.kind = 'request'
		           AND (
		               parent.answered_at IS NOT NULL
		               OR EXISTS (
		                   SELECT 1 FROM request_statuses prs
		                   WHERE prs.message_id = parent.id
		                     AND prs.agent_id = m.author_agent
		                     AND prs.answered_at IS NOT NULL
		               )
		           ),
		           FALSE
		       )
		FROM (
		    SELECT id FROM (
		        SELECT DISTINCT unread.id
		        FROM thread_participants tp
		        CROSS JOIN LATERAL (
		            SELECT m.id
		            FROM messages m
		            WHERE m.thread_id = tp.thread_id
		              AND m.id > ` + participationFloorSQL("$2", "$3") + `
		              AND ` + messageUnreceivedSQL("$2", "$3") + `
		            ORDER BY m.thread_id, m.id
		            LIMIT $4
		        ) unread
		        WHERE ` + participationOfSQL("$1", "$2") + `
		        UNION
		        SELECT m.id
		        FROM request_statuses rs
		        JOIN messages m ON m.id = rs.message_id
		        JOIN thread_participants tp ON tp.thread_id = m.thread_id
		        WHERE ` + openRequestDeliveryWhereSQL("$1", "$2") + `
		    ) combined
		    ORDER BY combined.id
		    LIMIT $4
		) picked
		JOIN messages m ON m.id = picked.id
		JOIN threads th ON th.id = m.thread_id
		LEFT JOIN messages parent ON parent.id = m.reply_to
		LEFT JOIN agents aa ON aa.id = m.author_agent
		LEFT JOIN machines am ON am.id = aa.machine_id
		LEFT JOIN users au ON au.id = COALESCE(aa.user_id, am.owner_user_id)
		LEFT JOIN sessions asess ON asess.id = m.author_session
		ORDER BY m.id ASC
	`

var undeliveredBreadcrumbsSQL = `
		SELECT b.id, b.thread_id, th.subject, th.content_key_id,
		       b.kind, b.line, b.content_key_id, COALESCE(ta.user_id, tm.owner_user_id, 0), b.created_at,
		       COALESCE(fa.id, 0),
		       COALESCE(fm.name, ''),
		       COALESCE(fa.name, ''),
		       COALESCE(fa.agent_type, ''),
		       COALESCE(fa.repo, ''),
		       COALESCE(fa.user_id, fm.owner_user_id, 0),
		       COALESCE(NULLIF(fu.display_name, ''), fu.login, '')
		FROM breadcrumbs b
		JOIN agents ta ON ta.id = b.to_agent
		LEFT JOIN machines tm ON tm.id = ta.machine_id
		LEFT JOIN threads th ON th.id = b.thread_id
		LEFT JOIN agents fa ON fa.id = b.from_agent
		LEFT JOIN machines fm ON fm.id = fa.machine_id
		LEFT JOIN users fu ON fu.id = COALESCE(fa.user_id, fm.owner_user_id)
		WHERE ` + breadcrumbUnreceivedSQL("$1", "$2", "$3") + `
		ORDER BY b.id ASC
		LIMIT $4
	`

// deliverySystemMeta is what rewriting a system message for its reader needs.
type deliverySystemMeta struct {
	causedByAgent int64
	event         string
	eventData     []byte
}

func (r *OrchestrationRepo) FetchUndeliveredItems(
	ctx context.Context,
	st domain.DeliverySessionState,
	afterMsgID, afterBCID int64,
	limit int,
) ([]domain.DeliveryItem, error) {
	if st.DeliveryHeld() {
		return []domain.DeliveryItem{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := QuerierFromContext(ctx, r.pool)

	msgItems, sysMeta, err := r.fetchUndeliveredMessages(ctx, q, st, afterMsgID, limit)
	if err != nil {
		return nil, err
	}
	annItems, err := r.fetchAnnouncementItems(ctx, q, st, afterMsgID, limit)
	if err != nil {
		return nil, err
	}
	msgItems = domain.WithAnnouncements(msgItems, annItems, limit)
	if err := quietFeedbackForOthers(ctx, q, st, msgItems, sysMeta); err != nil {
		return nil, err
	}
	if err := r.attachDeliverySecrets(ctx, q, st.SessionID, msgItems); err != nil {
		return nil, err
	}
	if err := r.attachDeliveryFiles(ctx, msgItems); err != nil {
		return nil, err
	}
	if err := r.attachDeliveryReplyFiles(ctx, st, msgItems); err != nil {
		return nil, err
	}
	if err := r.attachDeliveryAnswerProgress(ctx, q, msgItems); err != nil {
		return nil, err
	}
	bcItems, err := r.fetchUndeliveredBreadcrumbs(ctx, q, st, afterBCID, limit)
	if err != nil {
		return nil, err
	}

	items := domain.WithoutLoneQuietItems(domain.MergeDeliveryStreams(msgItems, bcItems, limit))
	recipientOwnerID, err := deliveryRecipientOwner(ctx, q, st, len(items))
	if err != nil {
		return nil, err
	}
	domain.StampDeliveryCursors(items, afterMsgID, afterBCID)
	nameForeignDeliveryAuthors(ctx, q, items, domain.ForeignDeliveryAuthors(items, recipientOwnerID))
	if err := attachDeliveryRequestTargets(ctx, q, recipientOwnerID, items); err != nil {
		return nil, err
	}
	sanitizeDeliverySystemMessages(ctx, q, recipientOwnerID, items, sysMeta)
	return items, nil
}

func (r *OrchestrationRepo) fetchUndeliveredMessages(
	ctx context.Context,
	q Querier,
	st domain.DeliverySessionState,
	afterMsgID int64,
	limit int,
) ([]domain.DeliveryItem, map[int64]deliverySystemMeta, error) {
	msgRows, err := q.Query(ctx, undeliveredMessagesSQL, st.AgentID, st.SessionID, afterMsgID, limit)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch undelivered messages for session %d: %w", st.SessionID, err)
	}
	sysMetaByMsgID := make(map[int64]deliverySystemMeta)
	msgItems := make([]domain.DeliveryItem, 0)
	for msgRows.Next() {
		it, meta, err := r.scanUndeliveredMessage(msgRows)
		if err != nil {
			msgRows.Close()
			return nil, nil, fmt.Errorf("scan undelivered message: %w", err)
		}
		if it.MessageKind == domain.MessageKindSystem {
			it.Quiet = domain.IsQuietSystemEvent(meta.event, meta.eventData)
			it.CarriesAnswer = domain.CarriesSystemAnswer(meta.event, meta.eventData)
			sysMetaByMsgID[it.MessageID] = meta
		}
		msgItems = append(msgItems, it)
	}
	msgRows.Close()
	if err := msgRows.Err(); err != nil {
		return nil, nil, err
	}
	return msgItems, sysMetaByMsgID, nil
}

func (r *OrchestrationRepo) scanUndeliveredMessage(rows interface{ Scan(dest ...any) error }) (domain.DeliveryItem, deliverySystemMeta, error) {
	var (
		it           domain.DeliveryItem
		meta         deliverySystemMeta
		machine      string
		threadKeyID  *string
		contentKeyID *string
	)
	it.Kind = "message"
	if err := rows.Scan(
		&it.MessageID, &it.ThreadID, &it.ThreadSubject, &threadKeyID, &it.MessageKind,
		&it.Content, &it.CreatedAt, &it.AuthorAgentID, &machine, &it.AuthorName,
		&it.AuthorType, &it.AuthorRepo, &it.AuthorRole, &it.AuthorCode,
		&it.AuthorOwnerUserID, &it.AuthorOwnerName, &it.RequestForMe,
		&meta.causedByAgent, &meta.event, &meta.eventData, &contentKeyID,
		&it.ReplyTo, &it.AnsweredRequest,
	); err != nil {
		return domain.DeliveryItem{}, deliverySystemMeta{}, err
	}
	var err error
	if it.ThreadSubject, err = r.crypto.readThreadText(it.ThreadID, "subject", threadKeyID, it.ThreadSubject); err != nil {
		return domain.DeliveryItem{}, deliverySystemMeta{}, fmt.Errorf("open thread %d subject: %w", it.ThreadID, err)
	}
	if it.Content, err = r.crypto.openMessageText(it.ThreadID, "content", contentKeyID, it.Content); err != nil {
		return domain.DeliveryItem{}, deliverySystemMeta{}, err
	}
	if meta.eventData, err = r.crypto.openMessageEventData(it.ThreadID, contentKeyID, meta.eventData); err != nil {
		return domain.DeliveryItem{}, deliverySystemMeta{}, err
	}
	it.AuthorHandle = domain.FormatAgentHandle(it.AuthorName, machine, it.AuthorType == domain.AgentTypeHuman)
	it.IsRequest = it.MessageKind == domain.MessageKindRequest
	return it, meta, nil
}

func (r *OrchestrationRepo) fetchUndeliveredBreadcrumbs(
	ctx context.Context,
	q Querier,
	st domain.DeliverySessionState,
	afterBCID int64,
	limit int,
) ([]domain.DeliveryItem, error) {
	bcRows, err := q.Query(ctx, undeliveredBreadcrumbsSQL, st.AgentID, st.SessionID, afterBCID, limit)
	if err != nil {
		return nil, fmt.Errorf("fetch undelivered breadcrumbs for session %d: %w", st.SessionID, err)
	}

	bcItems := make([]domain.DeliveryItem, 0)
	for bcRows.Next() {
		var (
			it            domain.DeliveryItem
			machine       string
			threadIDPtr   *int64
			threadSubject *string
			threadKeyID   *string
			bcKeyID       *string
			toOwnerUserID int64
		)
		it.Kind = "breadcrumb"
		if err := bcRows.Scan(
			&it.BreadcrumbID, &threadIDPtr, &threadSubject, &threadKeyID,
			&it.BreadcrumbKind, &it.Content, &bcKeyID, &toOwnerUserID, &it.CreatedAt,
			&it.AuthorAgentID, &machine, &it.AuthorName, &it.AuthorType, &it.AuthorRepo,
			&it.AuthorOwnerUserID, &it.AuthorOwnerName,
		); err != nil {
			bcRows.Close()
			return nil, fmt.Errorf("scan undelivered breadcrumb: %w", err)
		}
		if threadIDPtr != nil {
			it.ThreadID = *threadIDPtr
		}
		if it.ThreadSubject, err = r.crypto.readOptionalThreadText(it.ThreadID, "subject", threadKeyID, threadSubject); err != nil {
			bcRows.Close()
			return nil, fmt.Errorf("open thread %d subject: %w", it.ThreadID, err)
		}
		if it.Content, err = r.crypto.readBreadcrumbLine(threadIDPtr, toOwnerUserID, bcKeyID, it.Content); err != nil {
			bcRows.Close()
			return nil, fmt.Errorf("open breadcrumb %d line: %w", it.BreadcrumbID, err)
		}
		it.AuthorHandle = domain.FormatAgentHandle(it.AuthorName, machine, it.AuthorType == domain.AgentTypeHuman)
		bcItems = append(bcItems, it)
	}
	bcRows.Close()
	if err := bcRows.Err(); err != nil {
		return nil, err
	}
	return bcItems, nil
}

// deliveryRecipientOwner is the user the session works for, 0 when unknown.
func deliveryRecipientOwner(ctx context.Context, q Querier, st domain.DeliverySessionState, itemCount int) (int64, error) {
	recipientOwnerID := st.OwnerUserID
	if recipientOwnerID == 0 && itemCount > 0 {
		if st.MachineID > 0 {
			if err := q.QueryRow(ctx, `SELECT COALESCE(owner_user_id, 0) FROM machines WHERE id = $1`, st.MachineID).Scan(&recipientOwnerID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return 0, fmt.Errorf("load machine %d owner: %w", st.MachineID, err)
			}
		} else if st.AgentID > 0 {
			if err := q.QueryRow(ctx, `
				SELECT COALESCE(a.user_id, m.owner_user_id, 0)
				FROM agents a
				JOIN machines m ON m.id = a.machine_id
				WHERE a.id = $1
			`, st.AgentID).Scan(&recipientOwnerID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return 0, fmt.Errorf("load agent %d owner: %w", st.AgentID, err)
			}
		}
	}
	return recipientOwnerID, nil
}

// nameForeignDeliveryAuthors sets the public names of authors of other accounts.
func nameForeignDeliveryAuthors(ctx context.Context, q Querier, items []domain.DeliveryItem, foreignAuthorIDs []int64) {
	if len(foreignAuthorIDs) == 0 {
		return
	}
	pubNames := resolvePublicAgentNames(ctx, q, foreignAuthorIDs, nil)
	for i := range items {
		if pn, ok := pubNames[items[i].AuthorAgentID]; ok {
			items[i].AuthorPublicName = pn.Name
			items[i].AuthorPublicNameSource = pn.Source
			if items[i].AuthorOwnerName == "" {
				items[i].AuthorOwnerName = pn.Owner
			}
		}
	}
}

// sanitizeDeliverySystemMessages rewrites system messages and breadcrumbs for their reader.
func sanitizeDeliverySystemMessages(
	ctx context.Context,
	q Querier,
	recipientOwnerID int64,
	items []domain.DeliveryItem,
	sysMeta map[int64]deliverySystemMeta,
) {
	var (
		sysIdxs  []int
		sysBatch []systemMessageToSanitize
	)
	for i := range items {
		if items[i].Kind == "message" && items[i].MessageKind == domain.MessageKindSystem {
			meta := sysMeta[items[i].MessageID]
			sysIdxs = append(sysIdxs, i)
			sysBatch = append(sysBatch, systemMessageToSanitize{
				ThreadID:      items[i].ThreadID,
				CausedByAgent: meta.causedByAgent,
				Event:         meta.event,
				EventData:     meta.eventData,
				Content:       items[i].Content,
			})
		} else if items[i].Kind == "breadcrumb" {
			sysIdxs = append(sysIdxs, i)
			sysBatch = append(sysBatch, systemMessageToSanitize{
				ThreadID:      items[i].ThreadID,
				CausedByAgent: items[i].AuthorAgentID,
				Content:       items[i].Content,
			})
		}
	}
	if len(sysBatch) > 0 && recipientOwnerID > 0 {
		sanitized := sanitizeSystemMessagesBatch(ctx, q, recipientOwnerID, false, sysBatch)
		for k, idx := range sysIdxs {
			items[idx].Content = sanitized[k]
		}
	}
}

// attachDeliveryFiles sets the files of each message: a message may hold nothing else.
func (r *OrchestrationRepo) attachDeliveryFiles(ctx context.Context, items []domain.DeliveryItem) error {
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		if it.MessageKind != domain.MessageKindSystem {
			ids = append(ids, it.MessageID)
		}
	}
	files, err := NewMessagingRepo(r.pool).ListMessageFiles(ctx, ids)
	if err != nil {
		return err
	}
	for i := range items {
		for _, f := range files[items[i].MessageID] {
			if !f.Archived {
				items[i].Files = append(items[i].Files, f)
			}
		}
	}
	return nil
}

// attachDeliveryReplyFiles sets the file each delivered reply answers.
func (r *OrchestrationRepo) attachDeliveryReplyFiles(ctx context.Context, st domain.DeliverySessionState, items []domain.DeliveryItem) error {
	var ids []int64
	for _, it := range items {
		if it.ReplyTo > 0 {
			ids = append(ids, it.MessageID)
		}
	}
	files, err := NewMessagingRepo(r.pool).ListSeenReplyFiles(ctx, ids, st.AgentID, st.SessionID)
	if err != nil {
		return err
	}
	for i := range items {
		if f, ok := files[items[i].MessageID]; ok && items[i].Kind == "message" {
			items[i].ReplyFile = &f
		}
	}
	return nil
}

// attachDeliverySecrets marks messages that are secrets entrusted to the
// viewing session, with the sealed payload while it still exists.
func (r *OrchestrationRepo) attachDeliverySecrets(ctx context.Context, q Querier, sessionID int64, items []domain.DeliveryItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	idx := make(map[int64]int, len(items))
	for i := range items {
		ids = append(ids, items[i].MessageID)
		idx[items[i].MessageID] = i
	}
	rows, err := q.Query(ctx, `
		SELECT s.message_id, s.thread_id, s.id, s.note, s.content_key_id, p.ciphertext, p.nonce, p.key_id,
		       a.agent_type <> 'human', s.erased_at IS NOT NULL, s.expires_at
		FROM secrets s
		JOIN agents a ON a.id = s.entrusted_by
		JOIN secret_recipients sr ON sr.secret_id = s.id AND sr.session_id = $2
		LEFT JOIN secret_plaintexts p ON p.secret_id = s.id AND s.erased_at IS NULL AND a.agent_type = 'human'
		WHERE s.message_id = ANY($1) AND NOT s.for_human
	`, ids, sessionID)
	if err != nil {
		return fmt.Errorf("fetch delivery secrets for session %d: %w", sessionID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			msgID     int64
			threadID  int64
			ds        domain.DeliverySecret
			noteKeyID *string
			cipher    []byte
			nonce     []byte
			keyID     *string
		)
		if err := rows.Scan(&msgID, &threadID, &ds.SecretID, &ds.Note, &noteKeyID, &cipher, &nonce, &keyID, &ds.FromSession, &ds.Erased, &ds.ExpiresAt); err != nil {
			return fmt.Errorf("scan delivery secret: %w", err)
		}
		if ds.Note, err = r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("secrets", "note", threadID), noteKeyID, ds.Note); err != nil {
			return fmt.Errorf("open delivery secret %d note: %w", ds.SecretID, err)
		}
		if cipher != nil && keyID != nil {
			ds.HasPlaintext = true
			ds.Envelope = domain.SecretEnvelope{Ciphertext: cipher, Nonce: nonce, KeyID: *keyID}
		}
		if i, ok := idx[msgID]; ok {
			d := ds
			items[i].Secret = &d
		}
	}
	return rows.Err()
}

var _ orchestrationports.SecretReceiptRepository = (*OrchestrationRepo)(nil)

// MarkSecretsReceivedUpTo marks the session's pending human-to-agent secrets
// whose message is at or below the acknowledged cursor as received and erases
// the clear text once every recipient has received it.
func (r *OrchestrationRepo) MarkSecretsReceivedUpTo(ctx context.Context, sessionID, msgCursor int64, now time.Time) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		WITH marked AS (
			UPDATE secret_recipients sr
			SET received_at = $3
			FROM secrets s
			WHERE sr.secret_id = s.id
			  AND sr.session_id = $1
			  AND sr.received_at IS NULL
			  AND NOT s.for_human
			  AND EXISTS (SELECT 1 FROM agents a WHERE a.id = s.entrusted_by AND a.agent_type = 'human')
			  AND s.message_id <= $2
			RETURNING sr.secret_id
		),
		counted AS (
			UPDATE secrets s
			SET received_count = LEAST(s.recipient_count, s.received_count + 1)
			FROM marked m
			WHERE s.id = m.secret_id
			RETURNING s.id, s.received_count, s.recipient_count, s.erased_at
		)
		SELECT id FROM counted
		WHERE received_count >= recipient_count AND erased_at IS NULL
	`, sessionID, msgCursor, now)
	if err != nil {
		return nil, fmt.Errorf("mark secrets received for session %d: %w", sessionID, err)
	}
	var done []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan received secret: %w", err)
		}
		done = append(done, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range done {
		if _, err := q.Exec(ctx, `DELETE FROM secret_plaintexts WHERE secret_id = $1`, id); err != nil {
			return nil, fmt.Errorf("erase secret plaintext %d: %w", id, err)
		}
		if _, err := q.Exec(ctx, `
			UPDATE secrets SET erased_at = $2, erased_reason = 'delivered'
			WHERE id = $1 AND erased_at IS NULL
		`, id, now); err != nil {
			return nil, fmt.Errorf("mark secret %d erased: %w", id, err)
		}
	}
	return done, nil
}

// fetchAnnouncementItems returns the team announcements the session must hear
// as an active listening liaison of the team, in threads where it does not
// participate (participants already receive them through participation). The
// listening state is re-checked on every delivery: an active availability,
// listening direction, held by this very session, in a team thread open to the
// whole team. Only announcements written since the session started, neither by
// its own agent, nor deleted, nor withdrawn.
func (r *OrchestrationRepo) fetchAnnouncementItems(
	ctx context.Context,
	q Querier,
	st domain.DeliverySessionState,
	afterMsgID int64,
	limit int,
) ([]domain.DeliveryItem, error) {
	rows, err := q.Query(ctx, `
		SELECT m.id, m.thread_id, th.subject, th.content_key_id, m.kind, m.content, m.content_key_id, m.created_at,
		       COALESCE(aa.id, 0),
		       COALESCE(am.name, ''),
		       COALESCE(aa.name, ''),
		       COALESCE(aa.agent_type, ''),
		       COALESCE(aa.repo, ''),
		       COALESCE(asess.role, ''),
		       COALESCE(asess.code, ''),
		       COALESCE(aa.user_id, am.owner_user_id, 0),
		       COALESCE(NULLIF(au.display_name, ''), au.login, '')
		`+announcementSourceSQL+`
		LEFT JOIN agents aa ON aa.id = m.author_agent
		LEFT JOIN machines am ON am.id = aa.machine_id
		LEFT JOIN users au ON au.id = COALESCE(aa.user_id, am.owner_user_id)
		LEFT JOIN sessions asess ON asess.id = m.author_session
		WHERE `+announcementUnreceivedSQL("$1", "$2", "$3")+`
		ORDER BY m.id ASC
		LIMIT $4
	`, st.AgentID, st.SessionID, afterMsgID, limit)
	if err != nil {
		return nil, fmt.Errorf("fetch announcements for session %d: %w", st.SessionID, err)
	}
	defer rows.Close()
	var out []domain.DeliveryItem
	for rows.Next() {
		var (
			it           domain.DeliveryItem
			machine      string
			threadKeyID  *string
			contentKeyID *string
		)
		it.Kind = "message"
		if err := rows.Scan(
			&it.MessageID, &it.ThreadID, &it.ThreadSubject, &threadKeyID, &it.MessageKind,
			&it.Content, &contentKeyID, &it.CreatedAt, &it.AuthorAgentID, &machine, &it.AuthorName,
			&it.AuthorType, &it.AuthorRepo, &it.AuthorRole, &it.AuthorCode,
			&it.AuthorOwnerUserID, &it.AuthorOwnerName,
		); err != nil {
			return nil, fmt.Errorf("scan announcement: %w", err)
		}
		if it.ThreadSubject, err = r.crypto.readThreadText(it.ThreadID, "subject", threadKeyID, it.ThreadSubject); err != nil {
			return nil, fmt.Errorf("open thread %d subject: %w", it.ThreadID, err)
		}
		if it.Content, err = r.crypto.openMessageText(it.ThreadID, "content", contentKeyID, it.Content); err != nil {
			return nil, err
		}
		it.AuthorHandle = domain.FormatAgentHandle(it.AuthorName, machine, it.AuthorType == domain.AgentTypeHuman)
		it.IsRequest = true
		it.RequestForMe = true
		out = append(out, it)
	}
	return out, rows.Err()
}
