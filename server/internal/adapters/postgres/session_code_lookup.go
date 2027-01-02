package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

const sessionIsCurrentRelaySQL = `EXISTS (SELECT 1 FROM session_lineages cur WHERE cur.current_session_id = s.id)`

const sessionRelaysOrderSQL = ` ORDER BY ` + sessionIsCurrentRelaySQL + ` DESC, s.id DESC`

const sessionByCodeOrderSQL = sessionRelaysOrderSQL + ` LIMIT 1`

func sessionCodeIsSQL(param string) string { return "lower(s.code) = lower(" + param + ")" }

func sessionExactCodeIsSQL(param string) string { return "s.code = " + param }

func sessionExactCodeInSQL(param string) string { return "s.code = ANY(" + param + "::text[])" }

func sessionIDsByCodesSQL(param string) string {
	return `SELECT DISTINCT ON (s.code) s.id FROM sessions s WHERE ` + sessionExactCodeInSQL(param) + `
		ORDER BY s.code, ` + sessionIsCurrentRelaySQL + ` DESC, s.id DESC`
}

func sessionAddressInSQL(param string) string {
	return "(a.name || '@' || m.name || '#' || s.code) = ANY(" + param + "::text[])"
}

func lineageAddressSQL(param string) string {
	return `EXISTS (
		SELECT 1 FROM sessions rel
		JOIN agents ra ON ra.id = rel.agent_id
		JOIN machines rm ON rm.id = ra.machine_id
		WHERE (rel.id = s.id OR rel.lineage_id = s.lineage_id)
		  AND lower(ra.name || '@' || rm.name) = lower(` + param + `))`
}

func (r *MessagingRepo) ResolveRelayToWrite(ctx context.Context, ownerUserID, sessionID int64, address string) (domain.SessionDetail, bool, bool, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var had bool
	if address != "" {
		if err := querier.QueryRow(ctx, `
			SELECT `+lineageAddressSQL("$2")+` FROM sessions s WHERE s.id = $1
		`, sessionID, address).Scan(&had); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return domain.SessionDetail{}, false, false, fmt.Errorf("read the addresses of session %d: %w", sessionID, err)
		}
	}
	relay, err := r.crypto.scanSessionDetail(querier.QueryRow(ctx, sessionDetailSelect+`
		JOIN session_lineages l ON l.current_session_id = s.id
		JOIN sessions named ON named.lineage_id = l.id
		WHERE named.id = $1 AND s.id <> named.id
		  AND `+sessionVisibleToSQL("$2"), sessionID, ownerUserID))
	if errors.Is(err, domain.ErrNotFound) {
		return domain.SessionDetail{}, false, had, nil
	}
	if err != nil {
		return domain.SessionDetail{}, false, false, fmt.Errorf("resolve the current relay of session %d: %w", sessionID, err)
	}
	return relay, true, had, nil
}

const lineageCodeFreeSQL = `NOT EXISTS (SELECT 1 FROM session_lineages taken WHERE taken.code = s.code)`

func reserveSessionCode(ctx context.Context, q Querier, code string) error {
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('session_code:' || $1, 0))`, code); err != nil {
		return fmt.Errorf("lock session code: %w", err)
	}
	var taken bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM sessions WHERE code = $1)
		    OR EXISTS (SELECT 1 FROM session_lineages WHERE code = $1)
	`, code).Scan(&taken); err != nil {
		return fmt.Errorf("check session code: %w", err)
	}
	if taken {
		return domain.ErrConflict
	}
	return nil
}

func (r *SessionRepo) ListRelaysByCode(ctx context.Context, code string) ([]domain.SessionDetail, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, sessionDetailSelect+` WHERE `+sessionCodeIsSQL("$1")+sessionRelaysOrderSQL, code)
	if err != nil {
		return nil, fmt.Errorf("list the sessions of a code: %w", err)
	}
	defer rows.Close()
	var out []domain.SessionDetail
	for rows.Next() {
		detail, err := r.crypto.scanSessionDetail(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, detail)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate the sessions of a code: %w", err)
	}
	return out, nil
}
