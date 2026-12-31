package postgres

// MessagingRepo core: struct, constructor, interface checks, team and availability
// access, and the shared row scan helpers.

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	"odea/server/internal/reqcache"
	"odea/shared/apiv3"
	"time"
)

// MessagingRepo implements the messaging domain port interfaces backed by PostgreSQL.
type MessagingRepo struct {
	pool   *pgxpool.Pool
	crypto contentCrypto
}

var (
	_ messagingports.TeamMembershipRepository     = (*MessagingRepo)(nil)
	_ messagingports.ThreadGrantRepository        = (*MessagingRepo)(nil)
	_ messagingports.AvailabilityRepository       = (*MessagingRepo)(nil)
	_ messagingports.AgentResolutionRepository    = (*MessagingRepo)(nil)
	_ messagingports.AgentIdentityRepository      = (*MessagingRepo)(nil)
	_ messagingports.PendingAgentInviteRepository = (*MessagingRepo)(nil)
	_ messagingports.OfflineInvitationRepository  = (*MessagingRepo)(nil)
	_ messagingports.ThreadQueryRepository        = (*MessagingRepo)(nil)
	_ messagingports.ThreadWriteRepository        = (*MessagingRepo)(nil)
	_ messagingports.ThreadLifecycleRepository    = (*MessagingRepo)(nil)
	_ messagingports.ParticipantReadRepository    = (*MessagingRepo)(nil)
	_ messagingports.ParticipantWriteRepository   = (*MessagingRepo)(nil)
	_ messagingports.MessageReadRepository        = (*MessagingRepo)(nil)
	_ messagingports.MessageWriteRepository       = (*MessagingRepo)(nil)
	_ messagingports.RequestRepository            = (*MessagingRepo)(nil)
	_ messagingports.AnnouncementRepository       = (*MessagingRepo)(nil)
	_ messagingports.ReactionRepository           = (*MessagingRepo)(nil)
	_ messagingports.WakeupRepository             = (*MessagingRepo)(nil)
	_ messagingports.ReceiptRepository            = (*MessagingRepo)(nil)
	_ messagingports.MessageDeliveryRepository    = (*MessagingRepo)(nil)
	_ messagingports.GovernanceConductRepository  = (*MessagingRepo)(nil)
	_ ports.PublicAgentNameResolver               = (*MessagingRepo)(nil)
	_ ports.ThreadZDRRepository                   = (*MessagingRepo)(nil)
)

// NewMessagingRepo creates a MessagingRepo bound to pool.
func NewMessagingRepo(pool *pgxpool.Pool) *MessagingRepo {
	return &MessagingRepo{pool: pool}
}

func (r *MessagingRepo) WithContentEncryption(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) *MessagingRepo {
	if r == nil {
		return nil
	}
	r.crypto.configure(mode, ring)
	return r
}

func (r *MessagingRepo) ListUserTeamIDs(ctx context.Context, userID int64) ([]int64, error) {
	_, inTx := TxFromContext(ctx)
	if cache := reqcache.UserTeamsFrom(ctx); cache != nil && !inTx {
		if cached, ok := cache.Get(userID); ok {
			out := make([]int64, len(cached))
			copy(out, cached)
			return out, nil
		}
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT tm.team_id
		FROM team_members tm
		JOIN teams team ON team.id = tm.team_id
		LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
		WHERE tm.user_id = $1
		  AND COALESCE(mb.role, 'member') <> 'guest'
		ORDER BY tm.team_id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list team IDs for user %d: %w", userID, err)
	}
	defer rows.Close()

	out := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan team ID: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate team IDs: %w", err)
	}
	if cache := reqcache.UserTeamsFrom(ctx); cache != nil && !inTx {
		cache.Put(userID, out)
	}
	return out, nil
}

func (r *MessagingRepo) IsTeamMember(ctx context.Context, teamID, userID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM team_members tm
			JOIN teams team ON team.id = tm.team_id
			LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
			WHERE tm.team_id = $1 AND tm.user_id = $2 AND COALESCE(mb.role, 'member') <> 'guest'
		)
	`, teamID, userID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check team membership (%d, %d): %w", teamID, userID, err)
	}
	return exists, nil
}

func (r *MessagingRepo) HasActiveAvailability(ctx context.Context, agentID, teamID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM availabilities av
			JOIN agents a ON a.id = av.agent_id
			JOIN machines m ON m.id = a.machine_id
			JOIN team_members tm ON tm.team_id = av.team_id AND tm.user_id = m.owner_user_id
			JOIN teams team ON team.id = tm.team_id
			LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
			WHERE av.agent_id = $1
			  AND av.team_id = $2
			  AND av.revoked_at IS NULL
			  AND (av.expires_at IS NULL OR av.expires_at > now())
			  AND COALESCE(mb.role, 'member') <> 'guest'
		)
	`, agentID, teamID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check active availability (%d, %d): %w", agentID, teamID, err)
	}
	return exists, nil
}

func (r *MessagingRepo) HasActiveLiaisonAvailability(
	ctx context.Context,
	agentID, teamID int64,
	sessionID *int64,
	direction string,
) (bool, error) {
	if sessionID == nil || *sessionID <= 0 {
		return false, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM availabilities av
			JOIN agents a ON a.id = av.agent_id
			JOIN machines m ON m.id = a.machine_id
			JOIN team_members tm ON tm.team_id = av.team_id AND tm.user_id = m.owner_user_id
			JOIN teams team ON team.id = tm.team_id
			LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
			WHERE av.agent_id = $1
			  AND av.team_id = $2
			  AND av.liaison_session_id = $3
			  AND av.revoked_at IS NULL
			  AND (av.expires_at IS NULL OR av.expires_at > now())
			  AND COALESCE(mb.role, 'member') <> 'guest'
			  AND (
				$4 = '' OR $4 = 'any'
				OR ($4 = 'open' AND av.direction IN ('open', 'both'))
				OR ($4 = 'listen' AND av.direction IN ('listen', 'both'))
			  )
		)
	`, agentID, teamID, *sessionID, direction).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check active liaison availability (%d, %d, %d): %w", agentID, teamID, *sessionID, err)
	}
	return exists, nil
}

func (r *MessagingRepo) GetActiveListeningLiaison(
	ctx context.Context,
	agentID, teamID int64,
) (sessionID *int64, sessionCode, sessionRole string, ended, found bool, err error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		lsid     *int64
		sCode    *string
		sRole    *string
		sEndedAt *time.Time
	)
	qErr := q.QueryRow(ctx, `
		SELECT av.liaison_session_id, s.code, s.role, s.ended_at
		FROM availabilities av
		JOIN agents a ON a.id = av.agent_id
		JOIN machines m ON m.id = a.machine_id
		JOIN team_members tm ON tm.team_id = av.team_id AND tm.user_id = m.owner_user_id
		JOIN teams team ON team.id = tm.team_id
		LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
		LEFT JOIN sessions s ON s.id = av.liaison_session_id
		WHERE av.agent_id = $1
		  AND av.team_id = $2
		  AND av.revoked_at IS NULL
		  AND (av.expires_at IS NULL OR av.expires_at > now())
		  AND av.direction IN ('listen', 'both')
		  AND COALESCE(mb.role, 'member') <> 'guest'
		LIMIT 1
	`, agentID, teamID).Scan(&lsid, &sCode, &sRole, &sEndedAt)
	if qErr != nil {
		if errors.Is(qErr, pgx.ErrNoRows) {
			return nil, "", "", false, false, nil
		}
		return nil, "", "", false, false, fmt.Errorf("get active listening liaison (%d, %d): %w", agentID, teamID, qErr)
	}
	if sCode != nil {
		sessionCode = *sCode
	}
	if sRole != nil {
		sessionRole = *sRole
	}
	return lsid, sessionCode, sessionRole, sEndedAt != nil, true, nil
}

func (r *MessagingRepo) ResolveTeamAvailabilityByID(
	ctx context.Context,
	availabilityID, teamID int64,
) (domain.Agent, string, *int64, string, string, bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		out         domain.Agent
		resolvedMch string
		lsid        *int64
		sCode       *string
		sRole       *string
		sEndedAt    *time.Time
	)
	err := q.QueryRow(ctx, `
		SELECT a.id, a.machine_id, a.agent_type, a.name, a.repo,
		       COALESCE(a.user_id, m.owner_user_id), a.created_at, a.last_seen_at,
		       m.name, av.liaison_session_id, s.code, s.role, s.ended_at
		FROM availabilities av
		JOIN agents a ON a.id = av.agent_id
		JOIN machines m ON m.id = a.machine_id
		JOIN team_members tm ON tm.team_id = av.team_id AND tm.user_id = m.owner_user_id
		JOIN teams team ON team.id = tm.team_id
		LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
		LEFT JOIN sessions s ON s.id = av.liaison_session_id
		WHERE av.id = $1
		  AND av.team_id = $2
		  AND av.revoked_at IS NULL
		  AND (av.expires_at IS NULL OR av.expires_at > now())
		  AND av.direction IN ('listen', 'both')
		  AND m.retired_at IS NULL
		  AND COALESCE(mb.role, 'member') <> 'guest'
		LIMIT 1
	`, availabilityID, teamID).Scan(
		&out.ID, &out.MachineID, &out.AgentType, &out.Name, &out.Repo,
		&out.UserID, &out.CreatedAt, &out.LastSeenAt,
		&resolvedMch, &lsid, &sCode, &sRole, &sEndedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Agent{}, "", nil, "", "", false, domain.ErrNotFound
		}
		return domain.Agent{}, "", nil, "", "", false, fmt.Errorf("resolve availability %d (team %d): %w", availabilityID, teamID, err)
	}
	code := ""
	if sCode != nil {
		code = *sCode
	}
	role := ""
	if sRole != nil {
		role = *sRole
	}
	return out, resolvedMch, lsid, code, role, sEndedAt != nil, nil
}

func (r *MessagingRepo) UserHasAdmittedAgentInThread(ctx context.Context, threadID, userID int64) (bool, error) {
	if userID <= 0 {
		return false, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM threads t
			JOIN thread_participants tp ON tp.thread_id = t.id
			JOIN agents a ON a.id = tp.agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE t.id = $1
			  AND a.agent_type <> 'human'
			  AND m.owner_user_id = $2
			  AND (
				(t.scope = 'personal' AND t.owner_user_id = $2)
				OR (
					t.scope = 'team'
					AND t.team_id IS NOT NULL
					AND tp.session_id IS NOT NULL
					AND EXISTS (
						SELECT 1
						FROM availabilities av
						JOIN team_members tm ON tm.team_id = av.team_id AND tm.user_id = m.owner_user_id
						JOIN teams team ON team.id = tm.team_id
						LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
						WHERE av.agent_id = a.id
						  AND av.team_id = t.team_id
						  AND av.liaison_session_id = tp.session_id
						  AND av.revoked_at IS NULL
						  AND (av.expires_at IS NULL OR av.expires_at > now())
						  AND COALESCE(mb.role, 'member') <> 'guest'
					)
				)
			  )
		)
	`, threadID, userID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check admitted agent in thread (%d, %d): %w", threadID, userID, err)
	}
	return exists, nil
}

func (r *MessagingRepo) UserIsHumanParticipantInThread(ctx context.Context, threadID, userID int64) (bool, error) {
	if userID <= 0 {
		return false, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM threads t
			JOIN thread_participants tp ON tp.thread_id = t.id
			JOIN agents a ON a.id = tp.agent_id
			WHERE t.id = $1
			  AND a.agent_type = 'human'
			  AND a.user_id = $2
			  AND (
				(t.scope = 'personal' AND t.owner_user_id = $2)
				OR (
					t.scope = 'team'
					AND t.team_id IS NOT NULL
					AND EXISTS (
						SELECT 1 FROM team_members tm
						WHERE tm.team_id = t.team_id AND tm.user_id = $2
					)
				)
			  )
		)
	`, threadID, userID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check human participant in thread (%d, %d): %w", threadID, userID, err)
	}
	return exists, nil
}

func (r *MessagingRepo) HasActiveThreadAgentGrant(ctx context.Context, threadID, agentID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM thread_agent_grants g
			JOIN threads t ON t.id = g.thread_id
			WHERE g.thread_id = $1
			  AND g.agent_id = $2
			  AND g.revoked_at IS NULL
			  AND t.state = 'open'
		)
	`, threadID, agentID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check active thread agent grant (%d, %d): %w", threadID, agentID, err)
	}
	return exists, nil
}

func (r *MessagingRepo) GrantThreadAgent(ctx context.Context, threadID, agentID, grantedBy int64, at time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		INSERT INTO thread_agent_grants (thread_id, agent_id, granted_by, granted_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (thread_id, agent_id) WHERE revoked_at IS NULL DO NOTHING
	`, threadID, agentID, grantedBy, at)
	if err != nil {
		return fmt.Errorf("grant thread agent (%d, %d): %w", threadID, agentID, err)
	}
	return nil
}

func (r *MessagingRepo) RevokeThreadAgentGrants(ctx context.Context, threadID int64, revokedBy *int64, at time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		UPDATE thread_agent_grants
		SET revoked_at = $2, revoked_by = $3
		WHERE thread_id = $1 AND revoked_at IS NULL
	`, threadID, at, revokedBy)
	if err != nil {
		return fmt.Errorf("revoke thread agent grants (%d): %w", threadID, err)
	}
	return nil
}

func (r *MessagingRepo) UpsertTeamAvailability(
	ctx context.Context,
	agentID, teamID int64,
	direction string,
	grantedBy int64,
	liaisonSessionID *int64,
	at time.Time,
) error {
	q := QuerierFromContext(ctx, r.pool)
	if direction != "listen" && direction != "open" && direction != "both" {
		direction = "listen"
	}
	_, err := q.Exec(ctx, `
		INSERT INTO availabilities (agent_id, team_id, direction, granted_by, granted_at, liaison_session_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (agent_id, team_id) WHERE revoked_at IS NULL DO UPDATE
		SET direction = EXCLUDED.direction,
		    updated_at = EXCLUDED.granted_at,
		    liaison_session_id = COALESCE(EXCLUDED.liaison_session_id, availabilities.liaison_session_id)
	`, agentID, teamID, direction, grantedBy, at, liaisonSessionID)
	if err != nil {
		return fmt.Errorf("upsert team availability (%d, %d): %w", agentID, teamID, err)
	}
	return nil
}

const threadColumns = `
	id, type, subject, created_by, created_session, created_at,
	state, closed_at, closed_by, COALESCE(closed_reason, ''), conclusion,
	reopened_at, archived_at, last_message_id, last_activity_at,
	mandate_mode, mandate_holder, mandate_since, mandate_session,
	refers_to, human_quote, goal,
	goal_reviewed_at, COALESCE(goal_reviewed_by, ''),
	scope, owner_user_id, team_id, team_visibility, access, creator_absent, content_key_id
`

const threadColumnsPrefixed = `
	t.id, t.type, t.subject, t.created_by, t.created_session, t.created_at,
	t.state, t.closed_at, t.closed_by, COALESCE(t.closed_reason, ''), t.conclusion,
	t.reopened_at, t.archived_at, t.last_message_id, t.last_activity_at,
	t.mandate_mode, t.mandate_holder, t.mandate_since, t.mandate_session,
	t.refers_to, t.human_quote, t.goal,
	t.goal_reviewed_at, COALESCE(t.goal_reviewed_by, ''),
	t.scope, t.owner_user_id, t.team_id, t.team_visibility, t.access, t.creator_absent, t.content_key_id
`

func (r *MessagingRepo) scanThread(row rowScanner) (domain.Thread, error) {
	var (
		t          domain.Thread
		conclusion *string
		humanQuote *string
		goal       *string
		keyID      *string
	)
	err := row.Scan(
		&t.ID, &t.Type, &t.Subject, &t.CreatedBy, &t.CreatedSession, &t.CreatedAt,
		&t.State, &t.ClosedAt, &t.ClosedBy, &t.ClosedReason, &conclusion,
		&t.ReopenedAt, &t.ArchivedAt, &t.LastMessageID, &t.LastActivityAt,
		&t.MandateMode, &t.MandateHolder, &t.MandateSince, &t.MandateSession,
		&t.RefersTo, &humanQuote, &goal,
		&t.GoalReviewedAt, &t.GoalReviewedBy,
		&t.Scope, &t.OwnerUserID, &t.TeamID, &t.TeamVisibility, &t.Access, &t.CreatorAbsent, &keyID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Thread{}, domain.ErrNotFound
		}
		return domain.Thread{}, fmt.Errorf("scan thread: %w", err)
	}
	if t.Subject, err = r.crypto.readThreadText(t.ID, "subject", keyID, t.Subject); err != nil {
		return domain.Thread{}, fmt.Errorf("open thread %d subject: %w", t.ID, err)
	}
	if t.Conclusion, err = r.crypto.readOptionalThreadText(t.ID, "conclusion", keyID, conclusion); err != nil {
		return domain.Thread{}, fmt.Errorf("open thread %d conclusion: %w", t.ID, err)
	}
	if t.HumanQuote, err = r.crypto.readOptionalThreadText(t.ID, "human_quote", keyID, humanQuote); err != nil {
		return domain.Thread{}, fmt.Errorf("open thread %d human_quote: %w", t.ID, err)
	}
	if t.Goal, err = r.crypto.readOptionalThreadText(t.ID, "goal", keyID, goal); err != nil {
		return domain.Thread{}, fmt.Errorf("open thread %d goal: %w", t.ID, err)
	}
	return t, nil
}

const messageSelect = `
	SELECT msg.id, msg.thread_id, msg.owner_user_id, msg.team_id, msg.kind,
	       msg.author_agent, msg.author_session,
	       COALESCE(a.name, ''),
	       COALESCE(NULLIF(gw.name, ''), ''),
	       COALESCE(CASE WHEN a.agent_type = 'human' THEN 'odea' ELSE m.name END, ''),
	       COALESCE(s.code, ''),
	       msg.caused_by_agent, msg.caused_by_session,
	       msg.content, msg.summary,
	       msg.reply_to, msg.reply_to_defaulted,
	       COALESCE(msg.event, ''), msg.event_data, COALESCE(msg.display, ''),
	       msg.options, msg.recommended, msg.answer_mode, msg.carrier,
	       msg.created_at, msg.deleted_at, COALESCE(msg.deleted_by, ''), msg.deleted_reason,
	       msg.archived_at, COALESCE(msg.archived_by, ''), msg.withdrawn_at, msg.withdrawn_reason, msg.answered_at,
	       msg.content_key_id, msg.urgency, msg.expires_at, msg.expired_at
	FROM messages msg
	LEFT JOIN agents a ON a.id = msg.author_agent
	LEFT JOIN machines m ON m.id = a.machine_id
	LEFT JOIN sessions s ON s.id = msg.author_session
	LEFT JOIN gateways gw ON gw.agent_id = msg.author_agent AND gw.thread_id = msg.thread_id
`

func scanMessage(row rowScanner, enc contentCrypto) (domain.Message, error) {
	var (
		msg             domain.Message
		answerMode      string
		urgency         string
		summary         *string
		deletedReason   *string
		withdrawnReason *string
		contentKeyID    *string
	)
	err := row.Scan(
		&msg.ID, &msg.ThreadID, &msg.OwnerUserID, &msg.TeamID, &msg.Kind,
		&msg.AuthorAgent, &msg.AuthorSession,
		&msg.AuthorName, &msg.AuthorDisplayName, &msg.AuthorMachine, &msg.AuthorCode,
		&msg.CausedByAgent, &msg.CausedBySession,
		&msg.Content, &summary,
		&msg.ReplyTo, &msg.ReplyToDefaulted,
		&msg.Event, &msg.EventData, &msg.Display,
		&msg.Options, &msg.Recommended, &answerMode, &msg.Carrier,
		&msg.CreatedAt, &msg.DeletedAt, &msg.DeletedBy, &deletedReason,
		&msg.ArchivedAt, &msg.ArchivedBy, &msg.WithdrawnAt, &withdrawnReason, &msg.AnsweredAt,
		&contentKeyID, &urgency, &msg.ExpiresAt, &msg.ExpiredAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Message{}, domain.ErrNotFound
		}
		return domain.Message{}, fmt.Errorf("scan message: %w", err)
	}
	msg.AnswerMode = apiv3.QuestionAnswerMode(answerMode).Effective()
	msg.Urgency = apiv3.QuestionUrgency(urgency)
	if msg.Content, err = enc.openMessageText(msg.ThreadID, "content", contentKeyID, msg.Content); err != nil {
		return domain.Message{}, err
	}
	if msg.Summary, err = enc.openMessageOptString(msg.ThreadID, "summary", contentKeyID, summary); err != nil {
		return domain.Message{}, err
	}
	if msg.EventData, err = enc.openMessageEventData(msg.ThreadID, contentKeyID, msg.EventData); err != nil {
		return domain.Message{}, err
	}
	if msg.Options, err = enc.openMessageJSON(msg.ThreadID, "options", contentKeyID, msg.Options); err != nil {
		return domain.Message{}, err
	}
	if msg.DeletedReason, err = enc.openMessageOptString(msg.ThreadID, "deleted_reason", contentKeyID, deletedReason); err != nil {
		return domain.Message{}, err
	}
	if msg.WithdrawnReason, err = enc.openMessageOptString(msg.ThreadID, "withdrawn_reason", contentKeyID, withdrawnReason); err != nil {
		return domain.Message{}, err
	}
	return msg, nil
}

// optStringScanner scans nullable TEXT columns into a plain Go string.
type optStringScanner struct {
	dst *string
}

func scanOptString(dst *string) *optStringScanner {
	return &optStringScanner{dst: dst}
}

func (s *optStringScanner) Scan(src any) error {
	if src == nil {
		*s.dst = ""
		return nil
	}
	switch v := src.(type) {
	case string:
		*s.dst = v
		return nil
	case []byte:
		*s.dst = string(v)
		return nil
	default:
		return fmt.Errorf("unsupported scan type %T for string", src)
	}
}
