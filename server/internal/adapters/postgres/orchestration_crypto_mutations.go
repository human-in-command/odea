package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
)

func failSpawnActionTx(ctx context.Context, pool *pgxpool.Pool, crypto contentCrypto, actionID int64, result []byte, now time.Time) (bool, error) {
	resultSessionID, _ := parseActionResultSessionID(result)
	var updated bool
	err := withinTxIfNeeded(ctx, pool, func(txCtx context.Context) error {
		query := QuerierFromContext(txCtx, pool)
		locked, found, err := crypto.lockActionForUpdate(txCtx, query,
			`a.id = $1 AND a.type = $2 AND a.state IN ('requested', 'in_progress', 'done')`,
			actionID, domain.ActionTypeSessionSpawn)
		if err != nil || !found {
			return err
		}
		mergedResult, err := mergeJSONObject(locked.result, result)
		if err != nil {
			return err
		}
		sealed, err := crypto.sealActionFields(locked.ownerUserID, locked.keyID, locked.parameters, mergedResult)
		if err != nil {
			return err
		}
		if _, err := query.Exec(txCtx, `
			UPDATE actions
			SET state = 'failed',
			    parameters = $2,
			    result = $3,
			    content_key_id = $4,
			    result_session_id = COALESCE(
			        (SELECT s.id FROM sessions s WHERE s.id = $6::bigint),
			        result_session_id
			    ),
			    finished_at = $5
			WHERE id = $1
		`, actionID, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID, now, resultSessionID); err != nil {
			return err
		}
		updated = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("fail spawn action %d: %w", actionID, err)
	}
	return updated, nil
}

func mergeActionResultWhereTx(ctx context.Context, pool *pgxpool.Pool, crypto contentCrypto, whereSQL string, whereArgs []any, patch []byte) (bool, error) {
	var updated bool
	err := withinTxIfNeeded(ctx, pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, pool)
		locked, found, err := crypto.lockActionForUpdate(txCtx, q, whereSQL, whereArgs...)
		if err != nil || !found {
			return err
		}
		nextResult, err := mergeJSONObject(locked.result, patch)
		if err != nil {
			return err
		}
		sealed, err := crypto.sealActionFields(locked.ownerUserID, locked.keyID, locked.parameters, nextResult)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE actions
			SET parameters = $2, result = $3, content_key_id = $4
			WHERE id = $1
		`, locked.id, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID); err != nil {
			return err
		}
		updated = true
		return nil
	})
	return updated, err
}

func cancelCompactionsOfEndedSessionsTx(ctx context.Context, pool *pgxpool.Pool, crypto contentCrypto, now time.Time) ([]int64, error) {
	var ids []int64
	err := withinTxIfNeeded(ctx, pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, pool)
		rows, err := q.Query(txCtx, `
			SELECT a.id, a.parameters, a.content_key_id, `+actionOwnerUserIDSQL("a")+`, s.ended_at
			FROM actions a
			JOIN sessions s ON s.id = a.target_session_id
			WHERE s.ended_at IS NOT NULL
			  AND a.type = $1
			  AND a.state IN ('requested', 'in_progress')
			ORDER BY a.id ASC
			FOR UPDATE OF a
		`, domain.ActionTypeSessionCompact)
		if err != nil {
			return err
		}
		type lockedCompaction struct {
			id          int64
			params      []byte
			keyID       *string
			ownerUserID int64
			endedAt     time.Time
		}
		var list []lockedCompaction
		for rows.Next() {
			var item lockedCompaction
			if err := rows.Scan(&item.id, &item.params, &item.keyID, &item.ownerUserID, &item.endedAt); err != nil {
				rows.Close()
				return fmt.Errorf("scan cancelled compaction id: %w", err)
			}
			list = append(list, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, item := range list {
			plainParams, err := crypto.openActionJSON(item.ownerUserID, "parameters", item.keyID, item.params)
			if err != nil {
				return err
			}
			resJSON, err := json.Marshal(struct {
				Observed       string `json:"observed"`
				By             string `json:"by"`
				SessionEndedAt string `json:"session_ended_at"`
			}{
				Observed:       "session_ended",
				By:             "sweeper",
				SessionEndedAt: item.endedAt.UTC().Format("2006-01-02T15:04:05Z"),
			})
			if err != nil {
				return err
			}
			sealed, err := crypto.sealActionFields(item.ownerUserID, item.keyID, plainParams, resJSON)
			if err != nil {
				return err
			}
			if _, err := q.Exec(txCtx, `
				UPDATE actions
				SET state = 'cancelled', finished_at = $2, parameters = $3, result = $4, content_key_id = $5
				WHERE id = $1
			`, item.id, now, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID); err != nil {
				return err
			}
			ids = append(ids, item.id)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("cancel compactions of ended sessions: %w", err)
	}
	return ids, nil
}

func cancelActionsWithReason(ctx context.Context, querier Querier, crypto contentCrypto, whereSQL string, whereArgs []any, reason string, now time.Time) error {
	rows, err := querier.Query(ctx, `
		SELECT a.id, a.parameters, a.result, a.content_key_id, `+actionOwnerUserIDSQL("a")+`
		FROM actions a
		WHERE `+whereSQL+`
		ORDER BY a.id ASC
		FOR UPDATE OF a
	`, whereArgs...)
	if err != nil {
		return err
	}
	type lockedOrder struct {
		id          int64
		params      []byte
		result      []byte
		keyID       *string
		ownerUserID int64
	}
	var list []lockedOrder
	for rows.Next() {
		var item lockedOrder
		if err := rows.Scan(&item.id, &item.params, &item.result, &item.keyID, &item.ownerUserID); err != nil {
			rows.Close()
			return err
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, item := range list {
		plainParams, err := crypto.openActionJSON(item.ownerUserID, "parameters", item.keyID, item.params)
		if err != nil {
			return err
		}
		plainResult, err := crypto.openActionJSON(item.ownerUserID, "result", item.keyID, item.result)
		if err != nil {
			return err
		}
		nextResult, err := mergeJSONObjectKey(plainResult, "reason", reason)
		if err != nil {
			return err
		}
		sealed, err := crypto.sealActionFields(item.ownerUserID, item.keyID, plainParams, nextResult)
		if err != nil {
			return err
		}
		if _, err := querier.Exec(ctx, `
			UPDATE actions
			SET state = 'cancelled', finished_at = $2, parameters = $3, result = $4, content_key_id = $5
			WHERE id = $1
		`, item.id, now, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID); err != nil {
			return err
		}
	}
	return nil
}
