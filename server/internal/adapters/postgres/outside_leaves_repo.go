package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func outsideAgentSQL(agentAlias, machineAlias, ownerParam string) string {
	return `(` + agentAlias + `.agent_type = 'guest' OR (` + agentAlias + `.agent_type <> 'human'
		AND COALESCE(` + agentAlias + `.user_id, ` + machineAlias + `.owner_user_id) IS DISTINCT FROM ` + ownerParam + `))`
}

func outsideReservedThreadSQL(threadID, agentID string) string {
	return `EXISTS (
		SELECT 1 FROM agents entrant JOIN machines entry ON entry.id = entrant.machine_id
		CROSS JOIN LATERAL (SELECT ` + threadReservedToSQL(threadID) + ` AS owner_user_id) held
		WHERE entrant.id = ` + agentID + ` AND held.owner_user_id <> 0 AND ` + outsideAgentSQL("entrant", "entry", "held.owner_user_id") + `
	)`
}

func (r *CrewRepo) sendOutsideAway(ctx context.Context, threadID int64, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	var ownerUserID int64
	var login string
	if err := querier.QueryRow(ctx, `
		SELECT t.owner_user_id, u.login FROM threads t JOIN users u ON u.id = t.owner_user_id WHERE t.id = $1 FOR UPDATE OF t
	`, threadID).Scan(&ownerUserID, &login); err != nil {
		return fmt.Errorf("read the owner of thread %d: %w", threadID, err)
	}
	owner := domain.FormatHumanHandle(login)
	exits, err := closeGuestAccess(ctx, querier, threadID, login, owner, now)
	if err != nil {
		return err
	}
	removed, err := removeOutsideAgents(ctx, querier, threadID, ownerUserID, owner, now)
	if err != nil {
		return err
	}
	if _, err := querier.Exec(ctx, `
		UPDATE pending_invitations waiting SET state = 'cancelled', resolved_at = $3
		FROM agents a JOIN machines m ON m.id = a.machine_id
		WHERE waiting.agent_id = a.id AND waiting.thread_id = $1 AND waiting.state = 'pending'
		  AND `+outsideAgentSQL("a", "m", "$2::bigint")+`
	`, threadID, ownerUserID, now); err != nil {
		return fmt.Errorf("cancel the invitations of thread %d: %w", threadID, err)
	}
	for _, exit := range append(exits, removed...) {
		event, eventData, err := domain.EncodeEventFields(exit.event)
		if err != nil {
			return fmt.Errorf("encode an exit from thread %d: %w", threadID, err)
		}
		if _, err := insertLaunchSystemMessage(ctx, querier, r.crypto, threadID, &ownerUserID, nil, exit.line, &event, event, eventData, now); err != nil {
			return err
		}
	}
	return nil
}

type outsideExit struct {
	line  string
	event domain.RemovedEvent
}

func closeGuestAccess(ctx context.Context, querier Querier, threadID int64, login, owner string, now time.Time) ([]outsideExit, error) {
	var exits []outsideExit
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var gatewayID int64
		var guest string
		var isLive bool
		if err := rows.Scan(&gatewayID, &guest, &isLive); err != nil {
			return err
		}
		if isLive {
			exits = append(exits, outsideExit{line: fmt.Sprintf("%s closed the access of guest %q.", owner, guest), event: domain.RemovedEvent{
				Actor: domain.HumanEventActor(owner), Cause: domain.RemoveCauseGateway, Removed: guest,
				Gateway: &domain.GatewayEventDetail{GatewayID: gatewayID, Step: domain.GatewayStepRevoked},
			}})
		}
		return nil
	}, `
		UPDATE gateways SET revoked_at = $2, revoked_by_user = $3
		WHERE thread_id = $1 AND revoked_at IS NULL
		RETURNING id, name, expires_at > $2
	`, threadID, now, login); err != nil {
		return nil, fmt.Errorf("close the guest access of thread %d: %w", threadID, err)
	}
	return exits, nil
}

func removeOutsideAgents(ctx context.Context, querier Querier, threadID, ownerUserID int64, owner string, now time.Time) ([]outsideExit, error) {
	var exits []outsideExit
	agentIDs := []int64{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var agentID, sessionID int64
		var agentType, address string
		if err := rows.Scan(&agentID, &sessionID, &agentType, &address); err != nil {
			return err
		}
		agentIDs = append(agentIDs, agentID)
		if agentType != "guest" {
			exits = append(exits, outsideExit{line: fmt.Sprintf("%s removed %s from the thread.", owner, address), event: domain.RemovedEvent{
				Actor: domain.HumanEventActor(owner), Cause: domain.RemoveCauseRequested, AgentID: agentID, SessionID: sessionID, Removed: address,
			}})
		}
		return nil
	}, `
		WITH gone AS (
			DELETE FROM thread_participants tp USING agents a JOIN machines m ON m.id = a.machine_id
			WHERE tp.thread_id = $1 AND a.id = tp.agent_id AND `+outsideAgentSQL("a", "m", "$2::bigint")+`
			RETURNING tp.agent_id, tp.session_id, a.agent_type, a.name || '@' || m.name AS address
		)
		SELECT gone.agent_id, COALESCE(gone.session_id, 0), gone.agent_type, gone.address || COALESCE('#' || s.code, '')
		FROM gone LEFT JOIN sessions s ON s.id = gone.session_id
		ORDER BY gone.agent_id, gone.session_id
	`, threadID, ownerUserID); err != nil {
		return nil, fmt.Errorf("remove the agents from outside of thread %d: %w", threadID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE request_statuses rs SET closed_at = $3, closed_cause = 'left_thread'
		FROM messages m
		WHERE rs.message_id = m.id AND m.thread_id = $1 AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		  AND `+openRequestRowSQL("m", "rs")+` AND rs.agent_id = ANY($2::bigint[])
	`, threadID, agentIDs, now); err != nil {
		return nil, fmt.Errorf("close the requests of the agents that left thread %d: %w", threadID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE threads SET mandate_mode = 'floating', mandate_holder = NULL, mandate_since = NULL, mandate_session = NULL
		WHERE id = $1 AND mandate_holder = ANY($2::bigint[])
	`, threadID, agentIDs); err != nil {
		return nil, fmt.Errorf("lift the mandate of thread %d: %w", threadID, err)
	}
	return exits, nil
}
