package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
)

var _ authports.AdminJournal = (*AuthRepo)(nil)

func (r *AuthRepo) ListOwnedOrganizationIDs(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx,
		`SELECT organization_id FROM memberships WHERE user_id = $1 AND role = 'owner' ORDER BY organization_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list owned organizations user=%d: %w", userID, err)
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan owned organization: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate owned organizations: %w", err)
	}
	return ids, nil
}

func (r *AuthRepo) ListJournalActions(ctx context.Context, selection domain.JournalSelection, limit int) ([]domain.JournalEntry, error) {
	codes := make([]string, 0, len(selection.Actions))
	for _, action := range selection.Actions {
		codes = append(codes, string(action))
	}
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT a.id, a.action, a.at, COALESCE(actor.login, ''), COALESCE(actor.display_name, ''),
		       COALESCE(a.details_login, target.login, m.name, inv.label, inv.email,
		                CASE WHEN a.object_type <> 'team' THEN a.details_name END, ''),
		       COALESCE(tm.name, CASE WHEN a.object_type = 'team' THEN a.details_name END, ''),
		       COALESCE(org.name, '')
		FROM audit_log a
		LEFT JOIN users actor ON actor.id = a.actor_user_id
		LEFT JOIN users target ON a.object_type = 'user' AND target.id = a.object_id
		LEFT JOIN machines m ON a.object_type = 'machine' AND m.id = a.object_id
		LEFT JOIN invitations inv ON a.object_type = 'invitation' AND inv.id = a.object_id
		LEFT JOIN teams tm ON tm.id = CASE WHEN a.object_type = 'team' THEN a.object_id
		                                   ELSE a.details_team_id END
		CROSS JOIN LATERAL (SELECT COALESCE(
		       a.details_organization_id,
		       CASE WHEN a.object_type = 'organization' THEN a.object_id END,
		       tm.organization_id, inv.organization_id) AS id) scope
		LEFT JOIN organizations org ON org.id = scope.id
		WHERE a.action = ANY($1) AND ($2 OR scope.id = ANY($3))
		ORDER BY a.at DESC, a.id DESC
		LIMIT $4
	`, codes, selection.AllOrganizations, selection.OrganizationIDs, limit)
	if err != nil {
		return nil, fmt.Errorf("list journal actions: %w", err)
	}
	defer rows.Close()
	entries := make([]domain.JournalEntry, 0)
	for rows.Next() {
		var entry domain.JournalEntry
		var code string
		if err := rows.Scan(&entry.ID, &code, &entry.At, &entry.ActorLogin, &entry.ActorName,
			&entry.Subject, &entry.Team, &entry.Organization); err != nil {
			return nil, fmt.Errorf("scan journal action: %w", err)
		}
		kind, listed := domain.JournalKindOfAuditAction(domain.AuditAction(code))
		if !listed {
			return nil, fmt.Errorf("journal action %q has no kind", code)
		}
		entry.Kind = kind
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate journal actions: %w", err)
	}
	return entries, nil
}

func (r *AuthRepo) ListJournalSignIns(ctx context.Context, limit int) ([]domain.JournalEntry, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT l.id, l.at, COALESCE(u.login, ''), COALESCE(u.display_name, ''),
		       l.ok, l.ip, l.origin, l.browser, l.method, l.new_ip
		FROM ui_logins l
		LEFT JOIN users u ON u.id = l.user_id
		WHERE l.method = ANY($1)
		ORDER BY l.at DESC, l.id DESC
		LIMIT $2
	`, signInCodes(), limit)
	if err != nil {
		return nil, fmt.Errorf("list journal sign-ins: %w", err)
	}
	defer rows.Close()
	entries := make([]domain.JournalEntry, 0)
	for rows.Next() {
		entry := domain.JournalEntry{Kind: domain.JournalKindSignIn}
		var signIn domain.JournalSignIn
		if err := rows.Scan(&entry.ID, &entry.At, &entry.ActorLogin, &entry.ActorName,
			&signIn.OK, &signIn.IP, &signIn.Origin, &signIn.Browser, &signIn.Method, &signIn.NewIP); err != nil {
			return nil, fmt.Errorf("scan journal sign-in: %w", err)
		}
		entry.SignIn = &signIn
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate journal sign-ins: %w", err)
	}
	return entries, nil
}

func signInCodes() []string {
	methods := domain.JournalSignInMethods()
	codes := make([]string, 0, len(methods))
	for _, method := range methods {
		codes = append(codes, string(method))
	}
	return codes
}

func (r *AuthRepo) RecordAdminEntries(ctx context.Context, entries []domain.AuditLogEntry) error {
	for _, entry := range entries {
		if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
			INSERT INTO audit_log (at, actor_kind, actor_user_id, action, object_type, object_id, details)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, entry.At, entry.ActorKind, entry.ActorUserID, entry.Action, entry.ObjectType, entry.ObjectID, entry.Details); err != nil {
			return fmt.Errorf("record audit log %q: %w", entry.Action, err)
		}
	}
	return nil
}

func recordMachineLink(ctx context.Context, querier Querier, machineID int64) error {
	if _, err := querier.Exec(ctx, `
		INSERT INTO audit_log (at, actor_kind, actor_user_id, action, object_type, object_id, details)
		SELECT now(), CASE WHEN owner_user_id IS NULL THEN 'system' ELSE 'user' END, owner_user_id,
		       $2, 'machine', id, jsonb_build_object('name', name)
		FROM machines
		WHERE id = $1
	`, machineID, string(domain.AuditActionMachineLink)); err != nil {
		return fmt.Errorf("audit link of machine=%d: %w", machineID, err)
	}
	return nil
}

func recordMachineRemoval(ctx context.Context, querier Querier, machineID, actorUserID int64) error {
	actorKind := domain.AuditActorSystem
	var actor *int64
	if actorUserID > 0 {
		actorKind, actor = domain.AuditActorUser, &actorUserID
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO audit_log (at, actor_kind, actor_user_id, action, object_type, object_id, details)
		SELECT now(), $2, $3, $4, 'machine', id, jsonb_build_object('name', name)
		FROM machines
		WHERE id = $1 AND retired_at IS NULL
	`, machineID, actorKind, actor, string(domain.AuditActionMachineRemove)); err != nil {
		return fmt.Errorf("audit removal of machine=%d: %w", machineID, err)
	}
	return nil
}
