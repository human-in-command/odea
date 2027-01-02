package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

var (
	_ uiports.MachineActionsRepository   = (*UIRepo)(nil)
	_ uiports.MachineInventoryRepository = (*UIRepo)(nil)
)

func (r *UIRepo) GetOwnedMachine(ctx context.Context, machineID, ownerUserID int64) (domain.Machine, error) {
	var m domain.Machine
	err := r.q(ctx).QueryRow(ctx, `
		SELECT id, owner_user_id, name, is_operator, retired_at
		FROM machines
		WHERE id = $1 AND owner_user_id = $2
	`, machineID, ownerUserID).Scan(&m.ID, &m.OwnerUserID, &m.Name, &m.IsOperator, &m.RetiredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Machine{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Machine{}, fmt.Errorf("lookup machine %d: %w", machineID, err)
	}
	return m, nil
}

func revokeMachineTokensAndSessions(ctx context.Context, q Querier, crews *CrewRepo, machineID int64, now time.Time, revokedBy, reason string) (int64, error) {
	if _, err := q.Exec(ctx, `
		UPDATE machine_tokens
		SET revoked_at = $1, revoked_by = $2, revoked_reason = $3
		WHERE machine_id = $4 AND revoked_at IS NULL
	`, now, revokedBy, reason, machineID); err != nil {
		return 0, fmt.Errorf("revoke tokens for machine %d: %w", machineID, err)
	}
	sessTag, err := q.Exec(ctx, `
		UPDATE sessions
		SET ended_at = $1, end_reason = 'token_revoked'
		WHERE ended_at IS NULL
		  AND agent_id IN (SELECT id FROM agents WHERE machine_id = $2)
	`, now, machineID)
	if err != nil {
		return 0, fmt.Errorf("end sessions for machine %d: %w", machineID, err)
	}
	if err := expirePendingEntryRequestsForMachine(ctx, q, machineID, now); err != nil {
		return 0, err
	}
	cancelledSessions, err := cancelMachineHandoffNotesTx(ctx, crews.pool, crews.crypto, machineID, "machine revoked", now)
	if err != nil {
		return 0, err
	}
	if err := freeEndedSeatsOfMachine(ctx, crews, machineID, now); err != nil {
		return 0, err
	}
	sessionRepo := &SessionRepo{pool: crews.pool, crypto: crews.crypto}
	for _, cancelledSessionID := range cancelledSessions {
		if err := sessionRepo.cleanupEndedSessionThreads(ctx, cancelledSessionID, apiv3.SessionEndTokenRevoked, now); err != nil {
			return 0, err
		}
	}
	return sessTag.RowsAffected(), nil
}

func (r *UIRepo) RevokeMachine(ctx context.Context, machineID int64, now time.Time, revokedBy, reason string) (int64, error) {
	var sessionsEnded int64
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		n, err := revokeMachineTokensAndSessions(txCtx, r.q(txCtx), &CrewRepo{pool: r.pool, crypto: r.crypto}, machineID, now, revokedBy, reason)
		if err != nil {
			return err
		}
		sessionsEnded = n
		return nil
	})
	return sessionsEnded, err
}

func (r *UIRepo) WithdrawMachine(ctx context.Context, machineID, actorUserID int64, now time.Time, revokedBy, reason string) (int64, error) {
	var sessionsEnded int64
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if _, err := lockMachineReturn(txCtx, q, machineID); err != nil {
			return err
		}
		if err := closeMachinePending(txCtx, q, r.crypto, machineID, now); err != nil {
			return err
		}
		n, err := revokeMachineTokensAndSessions(txCtx, q, &CrewRepo{pool: r.pool, crypto: r.crypto}, machineID, now, revokedBy, reason)
		if err != nil {
			return err
		}
		if err := recordMachineRemoval(txCtx, q, machineID, actorUserID); err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `UPDATE machines SET retired_at = $1 WHERE id = $2`, now, machineID); err != nil {
			return fmt.Errorf("withdraw machine %d: %w", machineID, err)
		}
		sessionsEnded = n
		return nil
	})
	return sessionsEnded, err
}

func (r *UIRepo) MergeMachine(ctx context.Context, srcMachineID, dstMachineID, actorUserID int64, now time.Time, revokedBy, reason string) (int64, error) {
	var sessionsEnded int64
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if _, err := lockMachineReturn(txCtx, q, srcMachineID); err != nil {
			return err
		}
		if err := closeMachinePending(txCtx, q, r.crypto, srcMachineID, now); err != nil {
			return err
		}
		n, err := revokeMachineTokensAndSessions(txCtx, q, &CrewRepo{pool: r.pool, crypto: r.crypto}, srcMachineID, now, revokedBy, reason)
		if err != nil {
			return err
		}
		if err := recordMachineRemoval(txCtx, q, srcMachineID, actorUserID); err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE machines
			SET merged_into_machine_id = $1, retired_at = COALESCE(retired_at, $2)
			WHERE id = $3
		`, dstMachineID, now, srcMachineID); err != nil {
			return fmt.Errorf("merge machine %d into %d: %w", srcMachineID, dstMachineID, err)
		}
		sessionsEnded = n
		return nil
	})
	return sessionsEnded, err
}

func (r *UIRepo) GetOwnedToolAccountKey(ctx context.Context, accountID, ownerUserID int64) (string, error) {
	var key string
	err := r.q(ctx).QueryRow(ctx, `
		SELECT key
		FROM tool_accounts
		WHERE id = $1 AND owner_user_id = $2 AND ended_at IS NULL
	`, accountID, ownerUserID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("load tool account key %d: %w", accountID, err)
	}
	return key, nil
}

func (r *UIRepo) getGlobalMCPContext(ctx context.Context, machineID int64) (map[string]string, []string, *[]string, error) {
	existing, err := r.listGlobalMCPChoices(ctx, machineID)
	if err != nil {
		return nil, nil, nil, err
	}
	detected, err := r.listDetectedGlobalMCPs(ctx, machineID)
	if err != nil {
		return nil, nil, nil, err
	}
	var machCapsRaw []byte
	if err := r.q(ctx).QueryRow(ctx, `SELECT capabilities FROM machines WHERE id = $1`, machineID).Scan(&machCapsRaw); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, fmt.Errorf("load machine capabilities %d: %w", machineID, err)
	}
	var localAllowed *[]string
	if len(machCapsRaw) > 0 {
		var machDecl struct {
			LocalAllowedGlobalMCPs *[]string `json:"local_allowed_global_mcps"`
		}
		if json.Unmarshal(machCapsRaw, &machDecl) == nil {
			localAllowed = machDecl.LocalAllowedGlobalMCPs
		}
	}
	return existing, detected, localAllowed, nil
}

func (r *UIRepo) listGlobalMCPChoices(ctx context.Context, machineID int64) (map[string]string, error) {
	existing := make(map[string]string)
	rows, err := r.q(ctx).Query(ctx, `
		SELECT key, state
		FROM inventory_choices
		WHERE machine_id = $1 AND kind = 'global_mcp'
	`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list global_mcp choices for machine %d: %w", machineID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var k, st string
		if err := rows.Scan(&k, &st); err != nil {
			return nil, fmt.Errorf("scan global_mcp choice: %w", err)
		}
		existing[k] = st
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate global_mcp choices: %w", err)
	}
	return existing, nil
}

func (r *UIRepo) listDetectedGlobalMCPs(ctx context.Context, machineID int64) ([]string, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT capabilities
		FROM installations
		WHERE machine_id = $1
	`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list installation capabilities for machine %d: %w", machineID, err)
	}
	defer rows.Close()
	var detected []string
	for rows.Next() {
		var rawCaps []byte
		if err := rows.Scan(&rawCaps); err != nil {
			return nil, fmt.Errorf("scan installation capabilities: %w", err)
		}
		detected = append(detected, auditableGlobalMCPNames(rawCaps)...)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installation capabilities: %w", err)
	}
	slices.Sort(detected)
	return slices.Compact(detected), nil
}

func auditableGlobalMCPNames(rawCaps []byte) []string {
	decl := domain.ReadCapabilities(rawCaps)
	if decl.State == "absent" {
		return nil
	}
	var mcp apiv3.InstallationMCP
	if decl.MCP == nil || json.Unmarshal(decl.MCP, &mcp) != nil {
		return nil
	}
	if norm := mcp.Normalized(); norm != nil && norm.GlobalScope == apiv3.GlobalMCPAuditable {
		return norm.DetectedGlobalMCPs
	}
	return nil
}

func (r *UIRepo) DecideGlobalMCP(ctx context.Context, machineID int64, state string, decidedAt time.Time, decidedBy string, decide uiports.GlobalMCPDecider) error {
	return NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		var id int64
		if err := r.q(txCtx).QueryRow(txCtx, `SELECT id FROM machines WHERE id = $1 FOR UPDATE`, machineID).Scan(&id); err != nil {
			return fmt.Errorf("lock machine %d: %w", machineID, err)
		}
		existing, detected, localAllowed, err := r.getGlobalMCPContext(txCtx, machineID)
		if err != nil {
			return err
		}
		key, remove, err := decide(existing, detected, localAllowed)
		if err != nil {
			return err
		}
		if remove {
			if _, err := r.q(txCtx).Exec(txCtx, `
				DELETE FROM inventory_choices
				WHERE machine_id = $1 AND kind = 'global_mcp' AND key = $2
			`, machineID, key); err != nil {
				return fmt.Errorf("delete global_mcp choice: %w", err)
			}
			return nil
		}
		return r.UpsertInventoryChoice(txCtx, machineID, "global_mcp", key, state, decidedAt, decidedBy)
	})
}

func (r *UIRepo) UpsertInventoryChoice(ctx context.Context, machineID int64, kind, key, state string, decidedAt time.Time, decidedBy string) error {
	return NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		if _, err := r.q(txCtx).Exec(txCtx, `
			INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (machine_id, kind, key)
			DO UPDATE SET state = EXCLUDED.state, decided_at = EXCLUDED.decided_at, decided_by = EXCLUDED.decided_by
		`, machineID, kind, key, state, decidedAt, decidedBy); err != nil {
			return fmt.Errorf("upsert inventory choice: %w", err)
		}
		if domain.ChoiceKind(kind) != domain.ChoiceKindToolAccount {
			return nil
		}
		var ownerUserID int64
		if err := r.q(txCtx).QueryRow(txCtx, `SELECT owner_user_id FROM machines WHERE id = $1`, machineID).Scan(&ownerUserID); err != nil {
			return fmt.Errorf("read owner of machine %d: %w", machineID, err)
		}
		return NewOrchestrationRepo(r.pool).linkManagedAccounts(txCtx, ownerUserID, 0)
	})
}

func (r *UIRepo) SetIgnoredRepository(ctx context.Context, machineID int64, key string, ignored bool, ignoredAt time.Time, ignoredBy string) error {
	if ignored {
		_, err := r.q(ctx).Exec(ctx, `
			INSERT INTO ignored_repositories (machine_id, key, ignored_at, ignored_by)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (machine_id, key) DO UPDATE SET ignored_at = EXCLUDED.ignored_at, ignored_by = EXCLUDED.ignored_by
		`, machineID, key, ignoredAt, ignoredBy)
		if err != nil {
			return fmt.Errorf("ignore repository: %w", err)
		}
		return nil
	}
	return deleteIgnoredRepositorySpellings(ctx, r.q(ctx), machineID, key)
}

// Rows written before keys were canonical may hold other spellings of the same folder,
// e.g. `C:/Users/x` next to `c:\users\x`.
func deleteIgnoredRepositorySpellings(ctx context.Context, q Querier, machineID int64, key string) error {
	rows, err := q.Query(ctx, `SELECT key FROM ignored_repositories WHERE machine_id = $1`, machineID)
	if err != nil {
		return fmt.Errorf("list ignored repositories for machine %d: %w", machineID, err)
	}
	defer rows.Close()
	var victims []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return fmt.Errorf("scan ignored repository key: %w", err)
		}
		if k == key || domain.SameRepoPath(k, key) {
			victims = append(victims, k)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate ignored repositories for machine %d: %w", machineID, err)
	}
	if len(victims) == 0 {
		return nil
	}
	if _, err := q.Exec(ctx, `DELETE FROM ignored_repositories WHERE machine_id = $1 AND key = ANY($2::text[])`, machineID, victims); err != nil {
		return fmt.Errorf("delete ignored repositories for machine %d: %w", machineID, err)
	}
	return nil
}
