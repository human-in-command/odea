package postgres

import (
	"context"
	"errors"
	"fmt"
	"odea/shared/apiv3"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

// UIRepo implements uiports.ViewsRepository backed by PostgreSQL.
type UIRepo struct {
	pool   *pgxpool.Pool
	crypto contentCrypto
}

var (
	_ uiports.ViewsRepository           = (*UIRepo)(nil)
	_ uiports.UIOverviewViewsRepository = (*UIRepo)(nil)
	_ ports.TeamContextRepository       = (*UIRepo)(nil)
)

// NewUIRepo constructs a UIRepo bound to pool.
func NewUIRepo(pool *pgxpool.Pool) *UIRepo {
	return &UIRepo{pool: pool}
}

func (r *UIRepo) WithContentEncryption(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) *UIRepo {
	if r == nil {
		return nil
	}
	r.crypto.configure(mode, ring)
	return r
}

func (r *UIRepo) Orchestration() *OrchestrationRepo { return NewOrchestrationRepo(r.pool) }

func (r *UIRepo) q(ctx context.Context) Querier {
	return QuerierFromContext(ctx, r.pool)
}

func (r *UIRepo) GetUserProfile(ctx context.Context, userID int64) (uiports.UIUserProfile, error) {
	var (
		profile uiports.UIUserProfile
		display *string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT id, login, display_name, COALESCE(email, ''), platform_admin, kind, state, created_at,
		       display, auto_successor, auto_successor_threshold, auto_switch_on_unavailable,
		       wakeups_paused,
		       warm_hibernate_enabled, warm_hibernate_idle_minutes, warm_hibernate_context_min,
		       warm_hibernate_fallback_requests, warm_hibernate_fallback_tokens
		FROM users
		WHERE id = $1
	`, userID).Scan(
		&profile.User.ID,
		&profile.User.Login,
		&profile.User.DisplayName,
		&profile.User.Email,
		&profile.User.PlatformAdmin,
		&profile.User.Kind,
		&profile.User.State,
		&profile.User.CreatedAt,
		&display,
		&profile.AutoSuccessor,
		&profile.AutoSuccessorThreshold,
		&profile.AutoSwitchOnUnavailable,
		&profile.WakeupsPaused,
		&profile.WarmHibernateEnabled,
		&profile.WarmHibernateIdleMinutes,
		&profile.WarmHibernateContextMin,
		&profile.WarmHibernateFallbackRequests,
		&profile.WarmHibernateFallbackTokens,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uiports.UIUserProfile{}, domain.ErrNotFound
		}
		return uiports.UIUserProfile{}, fmt.Errorf("get ui user profile %d: %w", userID, err)
	}
	profile.Display = derefText(display)
	if profile.AutoSuccessorThreshold == nil || *profile.AutoSuccessorThreshold <= 0 {
		def := domain.DefaultAutoSuccessorThreshold
		profile.AutoSuccessorThreshold = &def
	}
	if profile.WarmHibernateIdleMinutes <= 0 {
		profile.WarmHibernateIdleMinutes = apiv3.WarmHibernateDefaultIdleMinutes
	}
	if profile.WarmHibernateContextMin <= 0 {
		profile.WarmHibernateContextMin = apiv3.WarmHibernateDefaultContextMin
	}

	rows, err := r.q(ctx).Query(ctx, `
		SELECT o.id, o.name, m.role, o.state
		FROM memberships m
		JOIN organizations o ON o.id = m.organization_id
		WHERE m.user_id = $1
		ORDER BY o.id ASC
	`, userID)
	if err != nil {
		return uiports.UIUserProfile{}, fmt.Errorf("list user organizations %d: %w", userID, err)
	}
	defer rows.Close()

	profile.Organizations = make([]uiports.UIOrganizationMembership, 0)
	for rows.Next() {
		var org uiports.UIOrganizationMembership
		if err := rows.Scan(&org.ID, &org.Name, &org.Role, &org.State); err != nil {
			return uiports.UIUserProfile{}, fmt.Errorf("scan user organization: %w", err)
		}
		profile.Organizations = append(profile.Organizations, org)
	}
	if err := rows.Err(); err != nil {
		return uiports.UIUserProfile{}, fmt.Errorf("iterate user organizations: %w", err)
	}
	return profile, nil
}

const uiUserSeesThreadSQL = `(
	(t.scope = 'personal' AND t.owner_user_id = $1)
	OR (
		t.scope = 'team'
		AND t.team_id IS NOT NULL
		AND (
			(COALESCE(t.team_visibility, 'team') = 'team' AND EXISTS (
				SELECT 1
				FROM team_members tm
				JOIN teams team ON team.id = tm.team_id
				LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
				WHERE tm.team_id = t.team_id
				  AND tm.user_id = $1
				  AND COALESCE(mb.role, 'member') <> 'guest'
			))
			OR EXISTS (
				SELECT 1
				FROM thread_participants tp
				JOIN agents pa ON pa.id = tp.agent_id
				JOIN team_members tm ON tm.team_id = t.team_id AND tm.user_id = $1
				WHERE tp.thread_id = t.id
				  AND pa.agent_type = 'human'
				  AND pa.user_id = $1
			)
			OR EXISTS (
				SELECT 1
				FROM thread_participants tp
				JOIN agents pa ON pa.id = tp.agent_id
				JOIN machines pm ON pm.id = pa.machine_id
				JOIN availabilities av ON av.agent_id = pa.id
				                       AND av.team_id = t.team_id
				                       AND av.liaison_session_id = tp.session_id
				                       AND av.revoked_at IS NULL
				                       AND (av.expires_at IS NULL OR av.expires_at > now())
				JOIN team_members tm ON tm.team_id = t.team_id AND tm.user_id = pm.owner_user_id
				JOIN teams team ON team.id = tm.team_id
				LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
				WHERE tp.thread_id = t.id
				  AND pa.agent_type <> 'human'
				  AND pm.owner_user_id = $1
				  AND tp.session_id IS NOT NULL
				  AND COALESCE(mb.role, 'member') <> 'guest'
			)
		)
	)
)`
