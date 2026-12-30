package postgres

// ContentRepo gateways: lifecycle, guest message listing, row scanning and
// gateway proposals.

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
	"time"
)

func (r *ContentRepo) CreateGateway(ctx context.Context, gw domain.GatewayRecord, now time.Time) (domain.GatewayRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO gateways (
			thread_id, name, agent_id, salt, code_hash, token_hash,
			created_by, created_by_user_id, created_at, expires_at,
			include_history, since_message_id, permissions
		) VALUES ($1, $2, $3, $4, $5, NULL, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id
	`, gw.ThreadID, gw.Name, gw.AgentID, gw.Salt, gw.CodeHash,
		gw.CreatedBy, gw.CreatedByUserID, now, gw.ExpiresAt,
		gw.IncludeHistory, gw.SinceMessageID, gw.NormalizedPermissions(),
	).Scan(&id)
	if err != nil {
		return domain.GatewayRecord{}, fmt.Errorf("insert gateway: %w", err)
	}
	return r.GetGatewayByID(ctx, id)
}

func (r *ContentRepo) ListGateways(ctx context.Context, threadID int64) ([]domain.GatewayRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT
			id, thread_id, name, agent_id, salt, code_hash, token_hash,
			created_by, created_by_user_id, created_at, expires_at,
			activated_at, last_seen_at, revoked_at, revoked_by_user,
			include_history, since_message_id, read_up_to, permissions
		FROM gateways
		WHERE thread_id = $1
		ORDER BY id ASC
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list gateways in thread %d: %w", threadID, err)
	}
	defer rows.Close()

	var out []domain.GatewayRecord
	for rows.Next() {
		gw, err := scanGatewayRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, gw)
	}
	return out, rows.Err()
}

func (r *ContentRepo) ListManagedGateways(ctx context.Context, userID int64) ([]domain.ManagedGateway, error) {
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT
			g.id, g.thread_id, g.name, g.permissions, g.expires_at,
			g.activated_at, g.last_seen_at, g.revoked_at,
			t.subject, t.content_key_id
		FROM gateways g
		JOIN threads t ON t.id = g.thread_id
		WHERE `+userThreadMemberSQL, userID)
	if err != nil {
		return nil, fmt.Errorf("list managed gateways of user %d: %w", userID, err)
	}
	defer rows.Close()

	var out []domain.ManagedGateway
	for rows.Next() {
		var (
			gateway domain.ManagedGateway
			keyID   *string
		)
		if err := rows.Scan(
			&gateway.ID, &gateway.ThreadID, &gateway.Name, &gateway.Permissions, &gateway.ExpiresAt,
			&gateway.ActivatedAt, &gateway.LastSeenAt, &gateway.RevokedAt,
			&gateway.ThreadSubject, &keyID,
		); err != nil {
			return nil, fmt.Errorf("scan managed gateway: %w", err)
		}
		if gateway.ThreadSubject, err = r.crypto.readThreadText(gateway.ThreadID, "subject", keyID, gateway.ThreadSubject); err != nil {
			return nil, fmt.Errorf("open thread %d subject: %w", gateway.ThreadID, err)
		}
		out = append(out, gateway)
	}
	return out, rows.Err()
}

func (r *ContentRepo) GetGatewayByCodeHash(ctx context.Context, codeHash string) (domain.GatewayRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	row := q.QueryRow(ctx, `
		SELECT
			id, thread_id, name, agent_id, salt, code_hash, token_hash,
			created_by, created_by_user_id, created_at, expires_at,
			activated_at, last_seen_at, revoked_at, revoked_by_user,
			include_history, since_message_id, read_up_to, permissions
		FROM gateways
		WHERE code_hash = $1
	`, codeHash)
	gw, err := scanGatewayRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.GatewayRecord{}, domain.ErrNotFound
		}
		return domain.GatewayRecord{}, fmt.Errorf("get gateway by code hash: %w", err)
	}
	return gw, nil
}

func (r *ContentRepo) GetGatewayByID(ctx context.Context, gwID int64) (domain.GatewayRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	row := q.QueryRow(ctx, `
		SELECT
			id, thread_id, name, agent_id, salt, code_hash, token_hash,
			created_by, created_by_user_id, created_at, expires_at,
			activated_at, last_seen_at, revoked_at, revoked_by_user,
			include_history, since_message_id, read_up_to, permissions
		FROM gateways
		WHERE id = $1
	`, gwID)
	gw, err := scanGatewayRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.GatewayRecord{}, domain.ErrNotFound
		}
		return domain.GatewayRecord{}, fmt.Errorf("get gateway %d: %w", gwID, err)
	}
	return gw, nil
}

func (r *ContentRepo) ActivateGateway(ctx context.Context, gwID int64, tokenHash string, now time.Time) (domain.GatewayRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE gateways
		SET token_hash = $1, activated_at = $2, last_seen_at = $2
		WHERE id = $3 AND activated_at IS NULL AND revoked_at IS NULL AND expires_at > $2
	`, tokenHash, now, gwID)
	if err != nil {
		return domain.GatewayRecord{}, fmt.Errorf("activate gateway %d: %w", gwID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.GatewayRecord{}, domain.Unauthorized(
			apiv3.RefusalCode("gateway_closed"),
			"This guest code or token is invalid (already used, expired, revoked, or unknown).",
			"Ask the person who invited you for a new code; they can find or recreate it from the thread.",
		)
	}
	return r.GetGatewayByID(ctx, gwID)
}

func (r *ContentRepo) TouchGateway(ctx context.Context, gwID int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `UPDATE gateways SET previous_call_at = last_seen_at, last_seen_at = $1 WHERE id = $2`, now, gwID)
	if err != nil {
		return fmt.Errorf("touch gateway %d: %w", gwID, err)
	}
	return nil
}

func (r *ContentRepo) RevokeGateway(ctx context.Context, threadID, gwID int64, revokedBy string, now time.Time) (domain.GatewayRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE gateways
		SET revoked_at = $1, revoked_by_user = $2
		WHERE id = $3 AND thread_id = $4 AND revoked_at IS NULL
	`, now, revokedBy, gwID, threadID)
	if err != nil {
		return domain.GatewayRecord{}, fmt.Errorf("revoke gateway %d: %w", gwID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.GatewayRecord{}, domain.ErrNotFound
	}
	return r.GetGatewayByID(ctx, gwID)
}

func (r *ContentRepo) ExtendGateway(ctx context.Context, threadID, gwID int64, newExpiresAt time.Time) (domain.GatewayRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE gateways
		SET expires_at = $1
		WHERE id = $2 AND thread_id = $3 AND revoked_at IS NULL
	`, newExpiresAt, gwID, threadID)
	if err != nil {
		return domain.GatewayRecord{}, fmt.Errorf("extend gateway %d: %w", gwID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.GatewayRecord{}, domain.ErrNotFound
	}
	return r.GetGatewayByID(ctx, gwID)
}

func (r *ContentRepo) RearmGateway(ctx context.Context, threadID, gwID int64, newSalt, newCodeHash string, newExpiresAt time.Time, includeHistory *bool, sinceMessageID *int64) (domain.GatewayRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		tag pgconn.CommandTag
		err error
	)
	if includeHistory != nil {
		var since any
		if !*includeHistory {
			since = sinceMessageID
		}
		tag, err = q.Exec(ctx, `
			UPDATE gateways
			SET salt = $1, code_hash = $2, token_hash = NULL, activated_at = NULL, revoked_at = NULL, revoked_by_user = NULL,
			    expires_at = $3, include_history = $4, since_message_id = $5
			WHERE id = $6 AND thread_id = $7
		`, newSalt, newCodeHash, newExpiresAt, *includeHistory, since, gwID, threadID)
	} else {
		tag, err = q.Exec(ctx, `
			UPDATE gateways
			SET salt = $1, code_hash = $2, token_hash = NULL, activated_at = NULL, revoked_at = NULL, revoked_by_user = NULL, expires_at = $3
			WHERE id = $4 AND thread_id = $5
		`, newSalt, newCodeHash, newExpiresAt, gwID, threadID)
	}
	if err != nil {
		return domain.GatewayRecord{}, fmt.Errorf("rearm gateway %d: %w", gwID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.GatewayRecord{}, domain.ErrNotFound
	}
	return r.GetGatewayByID(ctx, gwID)
}

// listGatewayMessagesSQL takes the thread, the ID to read after, the page size and
// the last message before the guest's entry, null when the guest has the history.
const listGatewayMessagesSQL = `
		SELECT
			msg.id, msg.kind, msg.content, msg.created_at,
			COALESCE(a.agent_type, ''),
			COALESCE(s.role, ''),
			COALESCE(
				gw.name,
				CASE
					WHEN msg.kind = 'system' OR a.id IS NULL THEN 'Odea'
					WHEN a.agent_type = 'human' OR m.is_interface THEN a.name
					ELSE COALESCE(NULLIF(s.role, ''), a.name)
				END
			),
			CASE
				WHEN msg.kind = 'system' OR a.id IS NULL THEN 'system'
				WHEN gw.id IS NOT NULL THEN 'guest'
				WHEN a.agent_type = 'human' OR m.is_interface THEN 'human'
				ELSE 'agent'
			END,
			CASE
				WHEN msg.kind = 'system' OR a.id IS NULL THEN ''
				WHEN gw.id IS NOT NULL THEN COALESCE(NULLIF(gw.name, ''), 'guest:' || gw.id::text)
				WHEN a.agent_type = 'human' OR m.is_interface THEN a.name
				ELSE COALESCE(NULLIF(s.role, ''), a.name)
			END,
			COALESCE(msg.kind <> 'system' AND a.id IS NOT NULL AND gw.id IS NULL AND (a.agent_type = 'human' OR m.is_interface), FALSE),
			COALESCE(msg.event, ''),
			msg.event_data,
			msg.content_key_id,
			COALESCE(msg.caused_by_agent, 0),
			COALESCE(msg.author_agent, 0),
			msg.viewing_doc,
			COALESCE(file.thread_id, 0),
			COALESCE(file.name, ''),
			file.content_key_id,
			COALESCE(file.id, 0),
			COALESCE(file.content_type, ''),
			reply.id,
			COALESCE(reply.kind, ''),
			COALESCE(reply.event, ''),
			reply.event_data,
			reply.content_key_id
		FROM messages msg
		LEFT JOIN agents a ON a.id = msg.author_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = msg.author_session
		LEFT JOIN gateways gw ON gw.agent_id = msg.author_agent AND gw.thread_id = msg.thread_id
		LEFT JOIN LATERAL (
			SELECT att.id, att.thread_id, att.name, att.content_type, att.content_key_id
			FROM message_files mf
			JOIN attachments att ON att.id = mf.attachment_id
			WHERE mf.message_id = msg.id AND att.thread_id = msg.thread_id AND att.archived_at IS NULL
			ORDER BY mf.position, att.id
			LIMIT 1
		) file ON TRUE
		LEFT JOIN messages reply ON reply.id = msg.reply_to
			AND reply.thread_id = msg.thread_id
			AND reply.deleted_at IS NULL
			AND reply.archived_at IS NULL
			AND ($4::bigint IS NULL OR reply.id > $4)
		WHERE msg.thread_id = $1
		  AND msg.deleted_at IS NULL
		  AND msg.archived_at IS NULL
		  AND msg.id > $2
		ORDER BY msg.id ASC
		LIMIT $3
`

func (r *ContentRepo) ListGatewayMessages(ctx context.Context, threadID int64, sinceMsgID *int64, afterID int64, limit int) ([]contentports.GatewayMessageRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	if limit <= 0 {
		limit = apiv3.PageLimitDefault
	}
	minID := afterID
	if sinceMsgID != nil && *sinceMsgID > minID {
		minID = *sinceMsgID
	}
	rows, err := q.Query(ctx, listGatewayMessagesSQL, threadID, minID, limit, sinceMsgID)
	if err != nil {
		return nil, fmt.Errorf("list gateway messages for thread %d: %w", threadID, err)
	}

	var (
		out      []contentports.GatewayMessageRow
		sysIdxs  []int
		sysBatch []systemMessageToSanitize
	)
	for rows.Next() {
		row, evtRaw, causedByAgent, err := scanGatewayMessage(rows, threadID, r.crypto)
		if err != nil {
			rows.Close()
			return nil, err
		}
		idx := len(out)
		out = append(out, row)
		if row.Message.Kind == domain.MessageKindSystem || row.Message.Kind == "systeme" {
			sysIdxs = append(sysIdxs, idx)
			sysBatch = append(sysBatch, systemMessageToSanitize{
				ThreadID:      threadID,
				CausedByAgent: causedByAgent,
				Event:         row.Event,
				EventData:     evtRaw,
				Content:       row.Message.Content,
			})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(sysBatch) > 0 {
		sanitized := sanitizeSystemMessagesBatch(ctx, q, 0, true, sysBatch)
		for k, idx := range sysIdxs {
			out[idx].Message.Content = sanitized[k]
		}
	}
	return out, nil
}

// scanGatewayMessage reads one row of listGatewayMessagesSQL, with the raw event
// data and the causing agent the system line rewriting needs.
func scanGatewayMessage(rows pgx.Rows, threadID int64, enc contentCrypto) (contentports.GatewayMessageRow, []byte, int64, error) {
	var (
		row           contentports.GatewayMessageRow
		agentType     string
		sessRole      string
		humanAddress  bool
		evtRaw        []byte
		msgKeyID      *string
		causedByAgent int64
		replyID       *int64
		replyKind     string
		replyEvent    string
		replyEvtRaw   []byte
		replyKeyID    *string
	)
	if err := rows.Scan(
		&row.Message.ID,
		&row.Message.Kind,
		&row.Message.Content,
		&row.Message.CreatedAt,
		&agentType,
		&sessRole,
		&row.Message.Author,
		&row.Message.AuthorKind,
		&row.Message.AuthorHandle,
		&humanAddress,
		&row.Event,
		&evtRaw,
		&msgKeyID,
		&causedByAgent,
		&row.AuthorAgentID,
		&row.ViewingDoc,
		&row.AttachmentThreadID,
		&row.AttachmentName,
		&row.AttachmentContentKeyID,
		&row.AttachmentID,
		&row.AttachmentContentType,
		&replyID,
		&replyKind,
		&replyEvent,
		&replyEvtRaw,
		&replyKeyID,
	); err != nil {
		return contentports.GatewayMessageRow{}, nil, 0, fmt.Errorf("scan gateway message: %w", err)
	}
	var err error
	if row.Message.Content, err = enc.openMessageText(threadID, "content", msgKeyID, row.Message.Content); err != nil {
		return contentports.GatewayMessageRow{}, nil, 0, err
	}
	if evtRaw, err = enc.openMessageEventData(threadID, msgKeyID, evtRaw); err != nil {
		return contentports.GatewayMessageRow{}, nil, 0, err
	}
	if replyID != nil {
		if replyEvtRaw, err = enc.openMessageEventData(threadID, replyKeyID, replyEvtRaw); err != nil {
			return contentports.GatewayMessageRow{}, nil, 0, err
		}
	}
	if humanAddress {
		row.Message.AuthorHandle = domain.FormatHumanHandle(row.Message.AuthorHandle)
	}
	row.EventData = evtRaw
	if replyID != nil {
		row.ReplyTarget = &contentports.GatewayReplyTarget{
			ID: *replyID, Kind: replyKind, Event: replyEvent, EventData: replyEvtRaw,
		}
	}
	if row.Message.AuthorKind == "agent" {
		name := domain.GuestAgentName(sessRole, agentType)
		row.Message.Author, row.Message.AuthorHandle = name, name
	}
	return row, evtRaw, causedByAgent, nil
}

type gatewayRowScanner interface {
	Scan(dest ...any) error
}

func scanGatewayRow(row gatewayRowScanner) (domain.GatewayRecord, error) {
	var (
		gw        domain.GatewayRecord
		revokedBy *string
	)
	err := row.Scan(
		&gw.ID, &gw.ThreadID, &gw.Name, &gw.AgentID, &gw.Salt, &gw.CodeHash, &gw.TokenHash,
		&gw.CreatedBy, &gw.CreatedByUserID, &gw.CreatedAt, &gw.ExpiresAt,
		&gw.ActivatedAt, &gw.LastSeenAt, &gw.RevokedAt, &revokedBy,
		&gw.IncludeHistory, &gw.SinceMessageID, &gw.ReadUpTo, &gw.Permissions,
	)
	if err != nil {
		return domain.GatewayRecord{}, err
	}
	if revokedBy != nil {
		gw.RevokedByUser = *revokedBy
	}
	return gw, nil
}

// --- Encrypted Secrets ---

const gatewayProposalColumns = `id, thread_id, action, target_gateway_id, name, duration_h, include_history, permissions,
	requester_agent_id, requester_session_id, requester_handle,
	state, reason, gateway_id, created_at, decided_at, content_key_id`

func (r *ContentRepo) scanGatewayProposal(row pgx.Row) (domain.GatewayProposal, error) {
	var (
		p     domain.GatewayProposal
		keyID *string
	)
	err := row.Scan(
		&p.ID, &p.ThreadID, &p.Action, &p.TargetGatewayID, &p.Name, &p.DurationHours, &p.IncludeHistory, &p.Permissions,
		&p.RequesterAgentID, &p.RequesterSession, &p.RequesterHandle,
		&p.State, &p.Reason, &p.GatewayID, &p.CreatedAt, &p.DecidedAt, &keyID,
	)
	if err != nil {
		return p, err
	}
	if p.Reason, err = r.crypto.readContentText(domain.ThreadContentScope("gateway_proposals", "reason", p.ThreadID), keyID, p.Reason); err != nil {
		return domain.GatewayProposal{}, fmt.Errorf("open gateway_proposals.reason: %w", err)
	}
	return p, nil
}

func (r *ContentRepo) CreateGatewayProposal(ctx context.Context, p domain.GatewayProposal, now time.Time) (domain.GatewayProposal, error) {
	q := QuerierFromContext(ctx, r.pool)
	action := p.NormalizedAction()
	storedReason, keyID, err := r.crypto.sealContentText(domain.ThreadContentScope("gateway_proposals", "reason", p.ThreadID), p.Reason)
	if err != nil {
		return domain.GatewayProposal{}, fmt.Errorf("insert gateway proposal: %w", err)
	}
	row := q.QueryRow(ctx, `
		INSERT INTO gateway_proposals (
			thread_id, action, target_gateway_id, name, duration_h, include_history, permissions,
			requester_agent_id, requester_session_id, requester_handle, reason, content_key_id, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING `+gatewayProposalColumns,
		p.ThreadID, action, p.TargetGatewayID, p.Name, p.DurationHours, p.IncludeHistory, p.NormalizedPermissions(),
		p.RequesterAgentID, p.RequesterSession, p.RequesterHandle, storedReason, keyID, now)
	out, err := r.scanGatewayProposal(row)
	if err != nil {
		return domain.GatewayProposal{}, fmt.Errorf("insert gateway proposal: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) GetGatewayProposal(ctx context.Context, id int64) (domain.GatewayProposal, error) {
	q := QuerierFromContext(ctx, r.pool)
	row := q.QueryRow(ctx, `SELECT `+gatewayProposalColumns+` FROM gateway_proposals WHERE id = $1 FOR UPDATE`, id)
	out, err := r.scanGatewayProposal(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.GatewayProposal{}, domain.ErrNotFound
		}
		return domain.GatewayProposal{}, fmt.Errorf("get gateway proposal %d: %w", id, err)
	}
	return out, nil
}

func (r *ContentRepo) DecideGatewayProposal(ctx context.Context, id int64, state, reason string, gatewayID *int64, decidedBy *int64, now time.Time) error {
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		var (
			threadID      int64
			existingKeyID *string
		)
		if err := q.QueryRow(txCtx, `
			SELECT thread_id, content_key_id
			FROM gateway_proposals
			WHERE id = $1
			FOR UPDATE
		`, id).Scan(&threadID, &existingKeyID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		mode := r.crypto.effectiveMode(existingKeyID, false)
		storedReason, keyID, err := domain.WriteStoredContent(mode, r.crypto.ring, domain.ThreadContentScope("gateway_proposals", "reason", threadID), reason)
		if err != nil {
			return fmt.Errorf("seal gateway_proposals.reason: %w", err)
		}
		_, err = q.Exec(txCtx, `
			UPDATE gateway_proposals
			SET state = $2, reason = $3, gateway_id = $4, decided_by = $5, decided_at = $6, content_key_id = $7
			WHERE id = $1
		`, id, state, storedReason, gatewayID, decidedBy, now, keyID)
		return err
	})
	if err != nil {
		return fmt.Errorf("decide gateway proposal %d: %w", id, err)
	}
	return nil
}

// GatewayReplyTargetReadable reports whether messageID is a live message in
// threadID visible past sinceMsgID.
func (r *ContentRepo) GatewayReplyTargetReadable(ctx context.Context, threadID, messageID int64, sinceMsgID *int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM messages
			WHERE id = $1
			  AND thread_id = $2
			  AND deleted_at IS NULL
			  AND archived_at IS NULL
			  AND ($3::bigint IS NULL OR id > $3)
		)
	`, messageID, threadID, sinceMsgID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check gateway reply_to %d in thread %d: %w", messageID, threadID, err)
	}
	return exists, nil
}
