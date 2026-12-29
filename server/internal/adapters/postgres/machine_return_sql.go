package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func lockMachineReturn(ctx context.Context, querier Querier, machineID int64) (domain.MachineReturn, error) {
	var (
		machine domain.MachineReturn
		into    *string
	)
	err := querier.QueryRow(ctx, `
		SELECT m.name, m.retired_at, target.name
		FROM machines m
		LEFT JOIN machines target ON target.id = m.merged_into_machine_id
		WHERE m.id = $1
		FOR UPDATE OF m
	`, machineID).Scan(&machine.Name, &machine.RetiredAt, &into)
	if errors.Is(err, pgx.ErrNoRows) {
		return machine, domain.ErrNotFound
	}
	if err != nil {
		return machine, fmt.Errorf("lock machine %d: %w", machineID, err)
	}
	if into != nil {
		machine.MergedInto = *into
	}
	return machine, nil
}

func closeMachinePending(ctx context.Context, querier Querier, crypto contentCrypto, machineID int64, now time.Time) error {
	args := []any{machineID, now}
	for _, s := range []struct {
		what, sql string
		args      []any
	}{
		{"installation codes", `
			UPDATE installation_codes SET expires_at = LEAST(expires_at, $2)
			WHERE id IN (
				SELECT id FROM installation_codes
				WHERE machine_id = $1 AND used_at IS NULL
				FOR UPDATE SKIP LOCKED
			)`, args},
		{"enrollments", `
			UPDATE enrollments e SET state = 'expired', expires_at = LEAST(e.expires_at, $2)
			FROM machines m
			WHERE m.id = $1 AND e.owner_user_id = m.owner_user_id
			  AND e.machine_name = m.name AND e.state = 'approved'`, args},
		{"tool reconnections", `
			UPDATE reconnect_streams
			SET step = 'cancelled', code = NULL, finished_at = $2, updated_at = $2
			WHERE machine_id = $1 AND finished_at IS NULL`, args},
	} {
		if _, err := querier.Exec(ctx, s.sql, s.args...); err != nil {
			return fmt.Errorf("close pending %s of machine %d: %w", s.what, machineID, err)
		}
	}
	if err := cancelActionsWithReason(ctx, querier, crypto, `
		a.state = 'requested'
		AND a.type = ANY($2::text[])
		AND (
		    EXISTS (SELECT 1 FROM installations i WHERE i.id = a.target_installation_id AND i.machine_id = $1)
		    OR EXISTS (SELECT 1 FROM sessions s JOIN agents ag ON ag.id = s.agent_id
		               WHERE s.id = a.target_session_id AND ag.machine_id = $1)
		    OR a.parameters->>'`+apiv3.ParamMachineID+`' = ($1::bigint)::text
		)
	`, []any{machineID, domain.ConnectorActionTypes()}, "machine_retired", now); err != nil {
		return fmt.Errorf("close pending orders of machine %d: %w", machineID, err)
	}
	return nil
}

func bringMachineBack(ctx context.Context, querier Querier, crypto contentCrypto, machineID int64, now time.Time) error {
	if _, err := querier.Exec(ctx, `
		UPDATE machine_tokens SET revoked_at = $2, revoked_by = 'odea', revoked_reason = 'machine retired'
		WHERE machine_id = $1 AND revoked_at IS NULL
	`, machineID, now); err != nil {
		return fmt.Errorf("revoke tokens of machine %d: %w", machineID, err)
	}
	if err := closeMachinePending(ctx, querier, crypto, machineID, now); err != nil {
		return err
	}
	if _, err := querier.Exec(ctx, `UPDATE machines SET retired_at = NULL WHERE id = $1`, machineID); err != nil {
		return fmt.Errorf("bring machine %d back: %w", machineID, err)
	}
	return nil
}
