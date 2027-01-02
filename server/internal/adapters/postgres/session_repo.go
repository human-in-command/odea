package postgres

// Session persistence: agents, session CRUD, attachments, patches and
// detail scanning.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	launchports "odea/server/internal/ports/launch"
	sessionports "odea/server/internal/ports/session"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

// SessionRepo implements sessionports.Lifecycle, sessionports.Queries, and related session ports backed by PostgreSQL.
type SessionRepo struct {
	pool   *pgxpool.Pool
	crypto contentCrypto
}

var (
	_ sessionports.Lifecycle                   = (*SessionRepo)(nil)
	_ sessionports.SessionBindings             = (*SessionRepo)(nil)
	_ sessionports.WaitingInvitationRepository = (*SessionRepo)(nil)
	_ sessionports.Queries                     = (*SessionRepo)(nil)
	_ authports.SessionLookup                  = (*SessionRepo)(nil)
	_ toolaccountsports.SessionStore           = (*SessionRepo)(nil)
	_ launchports.SessionStore                 = (*SessionRepo)(nil)
	_ launchports.SessionMetadataStore         = (*SessionRepo)(nil)
)

// NewSessionRepo creates a SessionRepo bound to pool.
func NewSessionRepo(pool *pgxpool.Pool) *SessionRepo {
	return &SessionRepo{pool: pool}
}

func (r *SessionRepo) WithContentEncryption(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) *SessionRepo {
	if r == nil {
		return nil
	}
	r.crypto.configure(mode, ring)
	return r
}

func (r *SessionRepo) GetOrCreateAgent(ctx context.Context, machineID int64, agentType, name, repo string, now time.Time) (domain.Agent, error) {
	q := QuerierFromContext(ctx, r.pool)
	var existing domain.Agent
	err := q.QueryRow(ctx, `
		SELECT id, machine_id, agent_type, name, repo, user_id, created_at, last_seen_at
		FROM agents
		WHERE machine_id = $1 AND name = $2
	`, machineID, name).Scan(
		&existing.ID, &existing.MachineID, &existing.AgentType, &existing.Name, &existing.Repo,
		&existing.UserID, &existing.CreatedAt, &existing.LastSeenAt,
	)
	if err == nil {
		if !strings.EqualFold(existing.AgentType, agentType) || !strings.EqualFold(existing.Repo, repo) {
			return domain.Agent{}, domain.Conflict(
				apiv3.CodeNameTakenOnMachine,
				fmt.Sprintf("Agent %q already exists on this machine as %s of repository %q.", name, existing.AgentType, existing.Repo),
				"Choose another name, or declare the agent_type and repo of the existing identity.",
			).WithDetail("existing", nameTakenDetails{
				AgentType: existing.AgentType, Repo: existing.Repo,
				Since: existing.CreatedAt.UTC().Format(time.RFC3339Nano),
			})
		}
		if _, err := q.Exec(ctx, `UPDATE agents SET last_seen_at = $2 WHERE id = $1`, existing.ID, now); err != nil {
			return domain.Agent{}, fmt.Errorf("touch agent %d: %w", existing.ID, err)
		}
		existing.LastSeenAt = now
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.Agent{}, fmt.Errorf("lookup agent %q on machine %d: %w", name, machineID, err)
	}

	var out domain.Agent
	err = q.QueryRow(ctx, `
		INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $5)
		RETURNING id, machine_id, agent_type, name, repo, user_id, created_at, last_seen_at
	`, machineID, agentType, name, repo, now).Scan(
		&out.ID, &out.MachineID, &out.AgentType, &out.Name, &out.Repo,
		&out.UserID, &out.CreatedAt, &out.LastSeenAt,
	)
	if err != nil {
		return domain.Agent{}, fmt.Errorf("create agent %q on machine %d: %w", name, machineID, err)
	}
	return out, nil
}

func (r *SessionRepo) CreateSession(ctx context.Context, s domain.Session) (domain.Session, error) {
	var (
		roleParam     any
		keyParam      any
		cwdParam      any
		remoteParam   any
		rootParam     any
		contractParam any
		hashParam     any
	)
	if s.SecretHash != "" {
		hashParam = string(s.SecretHash)
	}
	if s.Role != "" {
		roleParam = s.Role
	}
	if s.SessionKey != "" {
		keyParam = s.SessionKey
	}
	if s.CWD != "" {
		cwdParam = s.CWD
	}
	if s.RepoRemote != "" {
		remoteParam = s.RepoRemote
	}
	if s.RepoRoot != "" {
		rootParam = s.RepoRoot
	}
	var contractKeyID *string
	if len(s.TaskContract) > 0 {
		if r.crypto.mode == domain.ContentEncryptionOn {
			ownerUserID, err := loadAgentOwnerUserID(ctx, QuerierFromContext(ctx, r.pool), s.AgentID)
			if err != nil {
				return domain.Session{}, fmt.Errorf("create session: %w", err)
			}
			sealedContract, keyID, err := r.crypto.sealSessionTaskContract(ownerUserID, nil, s.TaskContract)
			if err != nil {
				return domain.Session{}, fmt.Errorf("create session: %w", err)
			}
			contractParam = sealedContract
			contractKeyID = keyID
		} else {
			contractParam = s.TaskContract
		}
	}
	wakeMode := s.WakeMode
	if !wakeMode.Valid() {
		wakeMode = domain.WakeModePoll
	}

	var (
		out      domain.Session
		role     *string
		sessKey  *string
		endRsn   *string
		cwd      *string
		remote   *string
		repoRoot *string
	)
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		if err := reserveSessionCode(txCtx, q, s.Code); err != nil {
			return err
		}
		if err := q.QueryRow(txCtx, `
		INSERT INTO sessions (
			agent_id, code, role, session_key, adapter, wake_mode,
			started_at, last_seen_at, inbox_msg_cursor, inbox_bc_cursor,
			pid, cwd, repo_remote, repo_root, news_through, task_contract, content_key_id,
			installation_id, tool_account_id, secret_hash
		)
		VALUES (
			$1, $2, $3, $4, $5, $6, $7, $7,
			COALESCE((SELECT max(id) FROM messages), 0),
			COALESCE((SELECT max(id) FROM breadcrumbs), 0),
			$8, $9, $10, $11, $12, $13, $17, $14, $15, $16
		)
		RETURNING id, agent_id, code, role, session_key, adapter, wake_mode,
		          started_at, last_seen_at, ended_at, end_reason, relaunch_state,
		          pid, cwd, repo_remote, repo_root,
		          installation_id, tool_account_id
	`, s.AgentID, s.Code, roleParam, keyParam, s.Adapter, wakeMode,
			s.StartedAt, s.PID, cwdParam, remoteParam, rootParam, s.NewsThrough, contractParam,
			s.InstallationID, s.ToolAccountID, hashParam, contractKeyID).Scan(
			&out.ID, &out.AgentID, &out.Code, &role, &sessKey, &out.Adapter, &out.WakeMode,
			&out.StartedAt, &out.LastSeenAt, &out.EndedAt, &endRsn, &out.RelaunchState,
			&out.PID, &cwd, &remote, &repoRoot,
			&out.InstallationID, &out.ToolAccountID,
		); err != nil {
			return err
		}
		if err := recordSessionToolVersion(txCtx, q, out.ID, s.InstallationID); err != nil {
			return err
		}
		_, err := startSessionLineage(txCtx, q, out.ID)
		return err
	})
	if err != nil {
		if isUniqueViolation(err) || errors.Is(err, domain.ErrConflict) {
			return domain.Session{}, fmt.Errorf("create session: %w", domain.ErrConflict)
		}
		return domain.Session{}, fmt.Errorf("create session: %w", err)
	}
	fillSessionOptionals(&out, role, sessKey, endRsn, cwd, remote, repoRoot)
	out.TaskContract = nilIfEmptyBytes(s.TaskContract)
	out.SecretHash = s.SecretHash
	return out, nil
}

func recordSessionToolVersion(ctx context.Context, querier Querier, sessionID int64, installationID *int64) error {
	if installationID == nil {
		return nil
	}
	if _, err := querier.Exec(ctx, `
		UPDATE sessions s
		SET tool_version = i.version, tool_version_major = i.version_major
		FROM installations i
		WHERE s.id = $1 AND i.id = $2
	`, sessionID, *installationID); err != nil {
		return fmt.Errorf("record the tool version of session %d: %w", sessionID, err)
	}
	return nil
}

func (r *SessionRepo) GetSessionByID(ctx context.Context, id int64) (domain.SessionDetail, error) {
	q := QuerierFromContext(ctx, r.pool)
	return r.crypto.scanSessionDetail(q.QueryRow(ctx, sessionDetailSelect+` WHERE s.id = $1`, id))
}

func (r *SessionRepo) GetSessionByCode(ctx context.Context, code string) (domain.SessionDetail, error) {
	q := QuerierFromContext(ctx, r.pool)
	return r.crypto.scanSessionDetail(q.QueryRow(ctx, sessionDetailSelect+` WHERE `+sessionCodeIsSQL("$1")+sessionByCodeOrderSQL, code))
}

func (r *SessionRepo) FindActiveSessionByKey(ctx context.Context, machineID int64, sessionKey string) (domain.SessionDetail, error) {
	q := QuerierFromContext(ctx, r.pool)
	return r.crypto.scanSessionDetail(q.QueryRow(ctx, sessionDetailSelect+`
		WHERE a.machine_id = $1 AND s.session_key = $2 AND s.ended_at IS NULL
		ORDER BY s.started_at DESC
		LIMIT 1
	`, machineID, sessionKey))
}

func (r *SessionRepo) FindRoleHolder(ctx context.Context, agentID int64, role string, excludeSessionID int64) (*domain.SessionDetail, error) {
	wantKey := domain.NormalizeRoleKey(role)
	if wantKey == "" {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, sessionDetailSelect+`
		WHERE s.agent_id = $1
		  AND s.ended_at IS NULL
		  AND s.role IS NOT NULL
		  AND ($2::bigint = 0 OR s.id <> $2)
		ORDER BY s.started_at ASC, s.id ASC
	`, agentID, excludeSessionID)
	if err != nil {
		return nil, fmt.Errorf("find role holder for agent %d: %w", agentID, err)
	}
	defer rows.Close()

	for rows.Next() {
		item, err := r.crypto.scanSessionDetail(rows)
		if err != nil {
			return nil, err
		}
		if domain.NormalizeRoleKey(item.Role) == wantKey {
			cp := item
			return &cp, nil
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate role holders for agent %d: %w", agentID, err)
	}
	return nil, nil
}

func (r *SessionRepo) UpdateSessionAttachment(
	ctx context.Context,
	sessionID int64,
	pid *int,
	cwd, repoRemote, repoRoot string,
	fillRole *string,
	now time.Time,
) (domain.SessionDetail, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		cwdParam    any
		remoteParam any
		rootParam   any
		roleParam   any
	)
	if cwd != "" {
		cwdParam = cwd
	}
	if repoRemote != "" {
		remoteParam = repoRemote
	}
	if repoRoot != "" {
		rootParam = repoRoot
	}
	if fillRole != nil && *fillRole != "" {
		roleParam = *fillRole
	}
	if _, err := q.Exec(ctx, `
		UPDATE sessions
		SET pid = COALESCE($2, pid),
		    cwd = COALESCE($3, cwd),
		    repo_remote = COALESCE($4, repo_remote),
		    repo_root = COALESCE($5, repo_root),
		    role = COALESCE(role, $6),
		    last_seen_at = $7
		WHERE id = $1
	`, sessionID, pid, cwdParam, remoteParam, rootParam, roleParam, now); err != nil {
		return domain.SessionDetail{}, fmt.Errorf("update attached session %d: %w", sessionID, err)
	}
	return r.GetSessionByID(ctx, sessionID)
}

func (r *SessionRepo) FindResumableSession(ctx context.Context, agentID int64, sessionKey string) (domain.SessionDetail, error) {
	if sessionKey == "" {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	resumable := domain.ResumableClosedEndReasons()
	reasons := make([]string, len(resumable))
	for i, reason := range resumable {
		reasons[i] = string(reason)
	}
	q := QuerierFromContext(ctx, r.pool)
	return r.crypto.scanSessionDetail(q.QueryRow(ctx, sessionDetailSelect+`
		WHERE s.agent_id = $1
		  AND s.session_key = $2
		  AND s.end_reason = ANY($3::text[])
		ORDER BY s.id DESC
		LIMIT 1
	`, agentID, sessionKey, reasons))
}

func (r *SessionRepo) LinkResumedSession(ctx context.Context, closedID, newSessionID int64, now time.Time) error {
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := linkResumedSession(txCtx, querier, closedID, newSessionID, now); err != nil {
			return err
		}
		if err := returnLineageToSeat(txCtx, r.pool, querier, r.crypto, newSessionID, now); err != nil {
			return err
		}
		return takeSeat(txCtx, querier, r.crypto, newSessionID, now)
	})
}

func linkResumedSession(ctx context.Context, q Querier, closedID, newSessionID int64, now time.Time) error {
	if err := continueSessionLineage(ctx, q, domain.LineageCauseResumption, closedID, newSessionID); err != nil {
		return err
	}
	tag, err := q.Exec(ctx, `
		UPDATE sessions AS resumed
		SET relaunch_of = closed.id, relaunch_state = 'restarted',
		    inbox_msg_cursor = closed.inbox_msg_cursor, inbox_bc_cursor = closed.inbox_bc_cursor,
		    installation_id = COALESCE(resumed.installation_id, closed.installation_id),
		    tool_account_id = COALESCE(resumed.tool_account_id, closed.tool_account_id),
		    model = COALESCE(resumed.model, closed.model),
		    reasoning = COALESCE(resumed.reasoning, closed.reasoning),
		    last_seen_at = $3
		FROM sessions AS closed
		WHERE resumed.id = $1 AND closed.id = $2
	`, newSessionID, closedID, now)
	if err != nil {
		return fmt.Errorf("resume closed session %d into %d: %w", closedID, newSessionID, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("resume closed session %d into %d: %w", closedID, newSessionID, domain.ErrNotFound)
	}
	return inheritSessionShade(ctx, q, closedID, newSessionID)
}

func (r *SessionRepo) TouchSession(ctx context.Context, id int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `UPDATE sessions SET last_seen_at = $2 WHERE id = $1`, id, now)
	if err != nil {
		return fmt.Errorf("touch session %d: %w", id, err)
	}
	return nil
}

func (r *SessionRepo) ListActiveSessions(ctx context.Context, filter domain.SessionFilter) ([]domain.SessionDetail, error) {
	q := QuerierFromContext(ctx, r.pool)
	limit := filter.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := q.Query(ctx, sessionDetailSelect+`
		WHERE s.ended_at IS NULL
		  AND ($1::bigint = 0 OR a.machine_id = $1)
		  AND ($2::bigint = 0 OR m.owner_user_id = $2)
		ORDER BY s.started_at DESC
		LIMIT $3
	`, filter.MachineID, filter.OwnerUserID, limit)
	if err != nil {
		return nil, fmt.Errorf("list active sessions: %w", err)
	}
	defer rows.Close()

	out := make([]domain.SessionDetail, 0)
	for rows.Next() {
		item, err := r.crypto.scanSessionDetail(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active sessions: %w", err)
	}
	return out, nil
}

func (r *SessionRepo) PatchSession(ctx context.Context, sessionID int64, role *string, clearRole bool, now time.Time) (domain.SessionDetail, error) {
	q := QuerierFromContext(ctx, r.pool)
	if clearRole {
		if _, err := q.Exec(ctx, `UPDATE sessions SET role = NULL, last_seen_at = $2 WHERE id = $1`, sessionID, now); err != nil {
			return domain.SessionDetail{}, fmt.Errorf("clear role for session %d: %w", sessionID, err)
		}
	} else if role != nil {
		if _, err := q.Exec(ctx, `UPDATE sessions SET role = $2, last_seen_at = $3 WHERE id = $1`, sessionID, *role, now); err != nil {
			return domain.SessionDetail{}, fmt.Errorf("set role for session %d: %w", sessionID, err)
		}
	}
	return r.GetSessionByID(ctx, sessionID)
}

func (r *SessionRepo) UpdateSessionReasoning(ctx context.Context, sessionID int64, reasoning string, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE sessions
		SET reasoning = $2, last_seen_at = $3
		WHERE id = $1
	`, sessionID, reasoning, now)
	if err != nil {
		return fmt.Errorf("update reasoning for session %d: %w", sessionID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *SessionRepo) SetSessionPromptCacheTTL(ctx context.Context, sessionID int64, ttl string) error {
	var param any
	if ttl != "" {
		param = ttl
	}
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE sessions
		SET prompt_cache_ttl = $2
		WHERE id = $1
	`, sessionID, param)
	if err != nil {
		return fmt.Errorf("set prompt_cache_ttl for session %d: %w", sessionID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *SessionRepo) SetSessionTaskContract(ctx context.Context, sessionID int64, contractJSON []byte) error {
	if len(contractJSON) == 0 {
		tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
			UPDATE sessions
			SET task_contract = NULL,
			    content_key_id = NULL
			WHERE id = $1
		`, sessionID)
		if err != nil {
			return fmt.Errorf("set task_contract for session %d: %w", sessionID, err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		return nil
	}
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		var (
			existingKeyID *string
			ownerUserID   int64
		)
		if err := q.QueryRow(txCtx, `
			SELECT s.content_key_id, COALESCE(a.user_id, m.owner_user_id, 0)
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			LEFT JOIN machines m ON m.id = a.machine_id
			WHERE s.id = $1
			FOR UPDATE OF s
		`, sessionID).Scan(&existingKeyID, &ownerUserID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrNotFound
			}
			return fmt.Errorf("lock session %d task_contract: %w", sessionID, err)
		}
		sealed, keyID, err := r.crypto.sealSessionTaskContract(ownerUserID, existingKeyID, contractJSON)
		if err != nil {
			return fmt.Errorf("set task_contract for session %d: %w", sessionID, err)
		}
		if _, err := q.Exec(txCtx, `
			UPDATE sessions
			SET task_contract = $2,
			    content_key_id = $3
			WHERE id = $1
		`, sessionID, sealed, keyID); err != nil {
			return fmt.Errorf("set task_contract for session %d: %w", sessionID, err)
		}
		return nil
	})
}

const sessionDetailSelect = `
	SELECT s.id, s.agent_id, s.code, s.role, s.session_key, s.adapter, s.wake_mode,
	       s.started_at, s.last_seen_at, s.ended_at, s.end_reason, s.relaunch_state,
	       s.pid, s.cwd, s.repo_remote, s.repo_root, s.task_contract,
	       s.installation_id, s.tool_account_id, COALESCE(s.model, ''),
	       a.name, a.agent_type, a.repo,
	       m.id, m.name, m.owner_user_id, EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state IN ('hibernated', 'launch')),
	       ` + sessionHandedOverSQL + `,
	       s.secret_hash, s.content_key_id, COALESCE(a.user_id, m.owner_user_id, 0),
	       COALESCE(s.tool_version_major, '')
	FROM sessions s
	JOIN agents a ON a.id = s.agent_id
	JOIN machines m ON m.id = a.machine_id
`

func (c contentCrypto) scanSessionDetail(row rowScanner) (domain.SessionDetail, error) {
	var (
		out         domain.SessionDetail
		role        *string
		sessKey     *string
		endRsn      *string
		cwd         *string
		remote      *string
		repoRoot    *string
		secretHash  *string
		keyID       *string
		taskOwnerID int64
	)
	err := row.Scan(
		&out.ID, &out.AgentID, &out.Code, &role, &sessKey, &out.Adapter, &out.WakeMode,
		&out.StartedAt, &out.LastSeenAt, &out.EndedAt, &endRsn, &out.RelaunchState,
		&out.PID, &cwd, &remote, &repoRoot, &out.TaskContract,
		&out.InstallationID, &out.ToolAccountID, &out.Model,
		&out.AgentName, &out.AgentType, &out.Repo,
		&out.MachineID, &out.MachineName, &out.OwnerUserID, &out.Hibernated, &out.HandedOver,
		&secretHash, &keyID, &taskOwnerID, &out.ToolVersionMajor,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SessionDetail{}, domain.ErrNotFound
		}
		return domain.SessionDetail{}, fmt.Errorf("scan session detail: %w", err)
	}
	if out.TaskContract, err = c.openSessionTaskContract(taskOwnerID, keyID, out.TaskContract); err != nil {
		return domain.SessionDetail{}, err
	}
	fillSessionOptionals(&out.Session, role, sessKey, endRsn, cwd, remote, repoRoot)
	if secretHash != nil {
		out.SecretHash = domain.SessionSecretHash(*secretHash)
	}
	return out, nil
}

func fillSessionOptionals(out *domain.Session, role, sessKey, endRsn, cwd, remote, repoRoot *string) {
	if role != nil {
		out.Role = *role
	}
	if sessKey != nil {
		out.SessionKey = *sessKey
	}
	if endRsn != nil {
		out.EndReason = apiv3.SessionEndReason(*endRsn)
	}
	if cwd != nil {
		out.CWD = *cwd
	}
	if remote != nil {
		out.RepoRemote = *remote
	}
	if repoRoot != nil {
		out.RepoRoot = *repoRoot
	}
}
