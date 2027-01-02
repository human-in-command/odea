package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
)

func withinTxIfNeeded(ctx context.Context, pool *pgxpool.Pool, fn func(ctx context.Context) error) error {
	if _, inTx := TxFromContext(ctx); inTx {
		return fn(ctx)
	}
	return NewTxManager(pool).WithinTx(ctx, fn)
}

func storedJSONClearKeys(table, column string) []string {
	col, ok := domain.LookupStoredTextColumn(table, column)
	if !ok {
		return nil
	}
	return col.ClearKeys
}

func handoffOwnerUserIDSQL(alias string) string {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return `COALESCE(` + prefix + `owner_user_id, (SELECT COALESCE(ha.user_id, hm.owner_user_id, 0) FROM agents ha LEFT JOIN machines hm ON hm.id = ha.machine_id WHERE ha.id = ` + prefix + `agent_id), 0)`
}

func actionOwnerUserIDSQL(alias string) string {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return `COALESCE(` +
		`(SELECT m.owner_user_id FROM installations i JOIN machines m ON m.id = i.machine_id WHERE i.id = ` + prefix + `target_installation_id), ` +
		`(SELECT COALESCE(ag.user_id, m.owner_user_id, 0) FROM sessions s JOIN agents ag ON ag.id = s.agent_id LEFT JOIN machines m ON m.id = ag.machine_id WHERE s.id = ` + prefix + `target_session_id), ` +
		`(SELECT ta.owner_user_id FROM tool_accounts ta WHERE ta.id = ` + prefix + `target_tool_account_id), ` +
		`0)`
}

func resolveHandoffOwnerUserID(ctx context.Context, querier Querier, ownerUserID *int64, agentID int64) (int64, error) {
	if ownerUserID != nil && *ownerUserID > 0 {
		return *ownerUserID, nil
	}
	return loadAgentOwnerUserID(ctx, querier, agentID)
}

func resolveActionOwnerUserID(ctx context.Context, querier Querier, targetInstID, targetSessionID, targetAccountID *int64) (int64, error) {
	var ownerUserID int64
	if err := querier.QueryRow(ctx, `
		SELECT COALESCE(
			(SELECT m.owner_user_id FROM installations i JOIN machines m ON m.id = i.machine_id WHERE i.id = $1::bigint),
			(SELECT COALESCE(ag.user_id, m.owner_user_id, 0) FROM sessions s JOIN agents ag ON ag.id = s.agent_id LEFT JOIN machines m ON m.id = ag.machine_id WHERE s.id = $2::bigint),
			(SELECT ta.owner_user_id FROM tool_accounts ta WHERE ta.id = $3::bigint),
			0
		)
	`, targetInstID, targetSessionID, targetAccountID).Scan(&ownerUserID); err != nil {
		return 0, fmt.Errorf("resolve action owner user id: %w", err)
	}
	return ownerUserID, nil
}

type sealedActionFields struct {
	parameters []byte
	result     []byte
	keyID      *string
}

func (c contentCrypto) sealActionFields(ownerUserID int64, existingKeyID *string, parameters, result []byte) (sealedActionFields, error) {
	mode := c.effectiveMode(existingKeyID, false)
	out := sealedActionFields{
		parameters: nilIfEmptyBytes(parameters),
		result:     nilIfEmptyBytes(result),
	}
	if mode != domain.ContentEncryptionOn || (len(out.parameters) == 0 && len(out.result) == 0) {
		return out, nil
	}
	if len(out.parameters) > 0 {
		sealed, keyID, err := domain.WriteStoredContentJSONWithClearKeys(
			mode, c.ring, domain.OwnerContentScope("actions", "parameters", ownerUserID),
			out.parameters, storedJSONClearKeys("actions", "parameters"),
		)
		if err != nil {
			return sealedActionFields{}, fmt.Errorf("seal actions.parameters: %w", err)
		}
		out.parameters = sealed
		out.keyID = keyID
	}
	if len(out.result) > 0 {
		sealed, keyID, err := domain.WriteStoredContentJSONWithClearKeys(
			mode, c.ring, domain.OwnerContentScope("actions", "result", ownerUserID),
			out.result, storedJSONClearKeys("actions", "result"),
		)
		if err != nil {
			return sealedActionFields{}, fmt.Errorf("seal actions.result: %w", err)
		}
		out.result = sealed
		if out.keyID == nil {
			out.keyID = keyID
		}
	}
	return out, nil
}

func (c contentCrypto) sealActionInsert(ctx context.Context, querier Querier, targetInstID, targetSessionID, targetAccountID *int64, parameters, result []byte) (sealedActionFields, error) {
	if c.mode != domain.ContentEncryptionOn || (len(parameters) == 0 && len(result) == 0) {
		return sealedActionFields{
			parameters: nilIfEmptyBytes(parameters),
			result:     nilIfEmptyBytes(result),
		}, nil
	}
	ownerUserID, err := resolveActionOwnerUserID(ctx, querier, targetInstID, targetSessionID, targetAccountID)
	if err != nil {
		return sealedActionFields{}, err
	}
	return c.sealActionFields(ownerUserID, nil, parameters, result)
}

func (c contentCrypto) openActionJSON(ownerUserID int64, column string, keyID *string, stored []byte) ([]byte, error) {
	if len(stored) == 0 {
		return nil, nil
	}
	plain, err := domain.ReadStoredContentJSONWithClearKeys(
		c.ring, domain.OwnerContentScope("actions", column, ownerUserID), keyID, stored,
	)
	if err != nil {
		return nil, fmt.Errorf("open actions.%s: %w", column, err)
	}
	return plain, nil
}

type sealedHandoffFields struct {
	handoffNote *string
	reason      *string
	parameters  []byte
	keyID       *string
}

func (c contentCrypto) sealHandoffFields(ownerUserID int64, existingKeyID *string, handoffNote, reason *string, parameters []byte) (sealedHandoffFields, error) {
	mode := c.effectiveMode(existingKeyID, false)
	out := sealedHandoffFields{
		handoffNote: handoffNote,
		reason:      reason,
		parameters:  nilIfEmptyBytes(parameters),
	}
	if mode != domain.ContentEncryptionOn || (handoffNote == nil && reason == nil && len(out.parameters) == 0) {
		return out, nil
	}
	if handoffNote != nil {
		sealed, keyID, err := domain.WriteStoredContent(mode, c.ring, domain.OwnerContentScope("handoffs", "handoff_note", ownerUserID), *handoffNote)
		if err != nil {
			return sealedHandoffFields{}, fmt.Errorf("seal handoffs.handoff_note: %w", err)
		}
		out.handoffNote = &sealed
		out.keyID = keyID
	}
	if reason != nil {
		sealed, keyID, err := domain.WriteStoredContent(mode, c.ring, domain.OwnerContentScope("handoffs", "reason", ownerUserID), *reason)
		if err != nil {
			return sealedHandoffFields{}, fmt.Errorf("seal handoffs.reason: %w", err)
		}
		out.reason = &sealed
		if out.keyID == nil {
			out.keyID = keyID
		}
	}
	if len(out.parameters) > 0 {
		sealed, keyID, err := domain.WriteStoredContentJSONWithClearKeys(
			mode, c.ring, domain.OwnerContentScope("handoffs", "parameters", ownerUserID),
			out.parameters, storedJSONClearKeys("handoffs", "parameters"),
		)
		if err != nil {
			return sealedHandoffFields{}, fmt.Errorf("seal handoffs.parameters: %w", err)
		}
		out.parameters = sealed
		if out.keyID == nil {
			out.keyID = keyID
		}
	}
	return out, nil
}

func (c contentCrypto) sealHandoffInsert(ctx context.Context, querier Querier, ownerUserID *int64, agentID int64, handoffNote, reason *string, parameters []byte) (sealedHandoffFields, error) {
	if c.mode != domain.ContentEncryptionOn || (handoffNote == nil && reason == nil && len(parameters) == 0) {
		return sealedHandoffFields{
			handoffNote: handoffNote,
			reason:      reason,
			parameters:  nilIfEmptyBytes(parameters),
		}, nil
	}
	resolvedOwner, err := resolveHandoffOwnerUserID(ctx, querier, ownerUserID, agentID)
	if err != nil {
		return sealedHandoffFields{}, err
	}
	return c.sealHandoffFields(resolvedOwner, nil, handoffNote, reason, parameters)
}

func (c contentCrypto) openHandoffOptText(ownerUserID int64, column string, keyID, stored *string) (*string, error) {
	if stored == nil {
		return nil, nil
	}
	plain, err := c.readContentText(domain.OwnerContentScope("handoffs", column, ownerUserID), keyID, *stored)
	if err != nil {
		return nil, fmt.Errorf("open handoffs.%s: %w", column, err)
	}
	return &plain, nil
}

func (c contentCrypto) openHandoffJSON(ownerUserID int64, keyID *string, stored []byte) ([]byte, error) {
	if len(stored) == 0 {
		return nil, nil
	}
	plain, err := domain.ReadStoredContentJSONWithClearKeys(
		c.ring, domain.OwnerContentScope("handoffs", "parameters", ownerUserID), keyID, stored,
	)
	if err != nil {
		return nil, fmt.Errorf("open handoffs.parameters: %w", err)
	}
	return plain, nil
}

func actionSelectColumns(alias string) string {
	p := ""
	if alias != "" {
		p = alias + "."
	}
	return p + `id, ` + p + `type, ` + p + `target_session_id, ` + p + `target_installation_id, ` + p + `target_tool_account_id,
		` + p + `requester_kind, ` + p + `requester_agent_id, ` + p + `requester_session_id, ` + p + `requester_handle,
		` + p + `origin_thread_id, ` + p + `parent_action_id, ` + p + `depth, ` + p + `state, ` + p + `parameters, ` + p + `result,
		` + p + `result_session_id, ` + p + `requested_at, ` + p + `finished_at, ` + p + `replaces_session_id,
		` + p + `content_key_id, ` + actionOwnerUserIDSQL(alias)
}

func (c contentCrypto) scanActionRow(row rowScanner) (domain.Action, error) {
	var (
		out         domain.Action
		keyID       *string
		ownerUserID int64
	)
	if err := row.Scan(
		&out.ID, &out.Type, &out.TargetSessionID, &out.TargetInstallationID, &out.TargetToolAccountID,
		&out.RequesterKind, &out.RequesterAgentID, &out.RequesterSessionID, &out.RequesterHandle,
		&out.OriginThreadID, &out.ParentActionID, &out.Depth, &out.State, &out.Parameters, &out.Result,
		&out.ResultSessionID, &out.RequestedAt, &out.FinishedAt, &out.ReplacesSessionID, &keyID, &ownerUserID,
	); err != nil {
		return domain.Action{}, err
	}
	var err error
	if out.Parameters, err = c.openActionJSON(ownerUserID, "parameters", keyID, out.Parameters); err != nil {
		return domain.Action{}, err
	}
	if out.Result, err = c.openActionJSON(ownerUserID, "result", keyID, out.Result); err != nil {
		return domain.Action{}, err
	}
	return out, nil
}

func handoffSelectColumns(alias string) string {
	p := ""
	if alias != "" {
		p = alias + "."
	}
	return p + `id, ` + p + `session_id, ` + p + `agent_id, ` + p + `state, ` + p + `requester_kind, ` + p + `requester_agent_id,
		` + p + `requester_session_id, ` + p + `requester_handle, ` + p + `requester_name, ` + p + `owner_user_id,
		` + p + `parameters, ` + p + `credit_switch, ` + p + `handoff_note, ` + p + `action_id, ` + p + `successor_session_id, ` + p + `end_mode,
		` + p + `end_action_id, ` + p + `reason, ` + p + `requested_at, ` + p + `due_at, ` + p + `deposited_at, ` + p + `done_at,
		` + p + `abandoned_at, ` + p + `seen_at, ` + p + `trigger_kind, ` + p + `trigger_context, ` + p + `trigger_threshold,
		` + p + `wait_ends_at, ` + p + `note_signal_bc_id, ` + p + `note_signal_acked_at, ` + p + `note_reminded_at,
		` + p + `wake_wait_cause, ` + p + `wake_waiting_since, ` + p + `wake_thread_id,
		` + p + `content_key_id, ` + handoffOwnerUserIDSQL(alias)
}

func (c contentCrypto) scanHandoffRow(row rowScanner) (domain.Handoff, error) {
	var (
		out           domain.Handoff
		reqName       *string
		note          *string
		endMode       *string
		reason        *string
		wakeWaitCause *string
		keyID         *string
		ownerUserID   int64
	)
	if err := row.Scan(
		&out.ID, &out.SessionID, &out.AgentID, &out.State, &out.RequesterKind, &out.RequesterAgentID,
		&out.RequesterSessionID, &out.RequesterHandle, &reqName, &out.OwnerUserID,
		&out.Parameters, &out.CreditSwitch, &note, &out.ActionID, &out.SuccessorSessionID, &endMode,
		&out.EndActionID, &reason, &out.RequestedAt, &out.DueAt, &out.DepositedAt, &out.DoneAt,
		&out.AbandonedAt, &out.SeenAt, &out.TriggerKind, &out.TriggerContext, &out.TriggerThreshold,
		&out.WaitEndsAt, &out.NoteSignalBCID, &out.NoteSignalAckedAt, &out.NoteRemindedAt,
		&wakeWaitCause, &out.WakeWaitingSince, &out.WakeThreadID,
		&keyID, &ownerUserID,
	); err != nil {
		return domain.Handoff{}, err
	}
	if wakeWaitCause != nil {
		out.WakeWaitCause = domain.WakeWaitCause(*wakeWaitCause)
	}
	var err error
	if note, err = c.openHandoffOptText(ownerUserID, "handoff_note", keyID, note); err != nil {
		return domain.Handoff{}, err
	}
	if reason, err = c.openHandoffOptText(ownerUserID, "reason", keyID, reason); err != nil {
		return domain.Handoff{}, err
	}
	if out.Parameters, err = c.openHandoffJSON(ownerUserID, keyID, out.Parameters); err != nil {
		return domain.Handoff{}, err
	}
	fillHandoffNullables(&out, reqName, note, endMode, reason)
	return out, nil
}

type lockedActionRow struct {
	id                   int64
	ownerUserID          int64
	keyID                *string
	parameters           []byte
	result               []byte
	resultSessionID      *int64
	targetToolAccountID  *int64
	targetInstallationID *int64
}

func (c contentCrypto) lockActionForUpdate(ctx context.Context, querier Querier, whereSQL string, args ...any) (lockedActionRow, bool, error) {
	var (
		row          lockedActionRow
		storedParams []byte
		storedResult []byte
	)
	err := querier.QueryRow(ctx, `
		SELECT a.id, `+actionOwnerUserIDSQL("a")+`, a.content_key_id,
		       a.parameters, a.result, a.result_session_id,
		       a.target_tool_account_id, a.target_installation_id
		FROM actions a
		WHERE `+whereSQL+`
		FOR UPDATE OF a
	`, args...).Scan(
		&row.id, &row.ownerUserID, &row.keyID,
		&storedParams, &storedResult, &row.resultSessionID,
		&row.targetToolAccountID, &row.targetInstallationID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return lockedActionRow{}, false, nil
	}
	if err != nil {
		return lockedActionRow{}, false, err
	}
	if row.parameters, err = c.openActionJSON(row.ownerUserID, "parameters", row.keyID, storedParams); err != nil {
		return lockedActionRow{}, false, err
	}
	if row.result, err = c.openActionJSON(row.ownerUserID, "result", row.keyID, storedResult); err != nil {
		return lockedActionRow{}, false, err
	}
	return row, true, nil
}

type lockedHandoffRow struct {
	id          int64
	sessionID   int64
	triggerKind string
	ownerUserID int64
	keyID       *string
	handoffNote *string
	reason      *string
	parameters  []byte
}

func (c contentCrypto) lockHandoffForUpdate(ctx context.Context, querier Querier, whereSQL string, args ...any) (lockedHandoffRow, bool, error) {
	rows, err := c.lockHandoffsForUpdate(ctx, querier, whereSQL, args...)
	if err != nil {
		return lockedHandoffRow{}, false, err
	}
	if len(rows) == 0 {
		return lockedHandoffRow{}, false, nil
	}
	return rows[0], true, nil
}

func (c contentCrypto) lockHandoffsForUpdate(ctx context.Context, querier Querier, whereSQL string, args ...any) ([]lockedHandoffRow, error) {
	rows, err := querier.Query(ctx, `
		SELECT h.id, h.session_id, COALESCE(h.trigger_kind, 'manual'), `+handoffOwnerUserIDSQL("h")+`,
		       h.content_key_id, h.handoff_note, h.reason, h.parameters
		FROM handoffs h
		WHERE `+whereSQL+`
		ORDER BY h.id ASC
		FOR UPDATE OF h
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []lockedHandoffRow
	for rows.Next() {
		var (
			row          lockedHandoffRow
			storedNote   *string
			storedReason *string
			storedParams []byte
		)
		if err := rows.Scan(
			&row.id, &row.sessionID, &row.triggerKind, &row.ownerUserID,
			&row.keyID, &storedNote, &storedReason, &storedParams,
		); err != nil {
			return nil, err
		}
		if row.handoffNote, err = c.openHandoffOptText(row.ownerUserID, "handoff_note", row.keyID, storedNote); err != nil {
			return nil, err
		}
		if row.reason, err = c.openHandoffOptText(row.ownerUserID, "reason", row.keyID, storedReason); err != nil {
			return nil, err
		}
		if row.parameters, err = c.openHandoffJSON(row.ownerUserID, row.keyID, storedParams); err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

func silentlyCancelPendingHandoffNotesTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	crypto contentCrypto,
	sessionID int64,
	cause domain.HandoffAbandonCause,
	reason string,
	now time.Time,
) (int64, error) {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		trimmed = "session ended"
	}
	trimmed = domain.TruncateRunes(trimmed, 500)
	var affected int64
	err := withinTxIfNeeded(ctx, pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, pool)
		locked, err := crypto.lockHandoffsForUpdate(txCtx, q,
			`h.session_id = $1 AND h.state = 'handoff_note' AND h.successor_session_id IS NULL`, sessionID)
		if err != nil {
			return err
		}
		for _, row := range locked {
			nextReason := row.reason
			if nextReason == nil {
				rCopy := trimmed
				nextReason = &rCopy
			}
			sealed, err := crypto.sealHandoffFields(row.ownerUserID, row.keyID, row.handoffNote, nextReason, row.parameters)
			if err != nil {
				return err
			}
			var isDeposited bool
			if err := q.QueryRow(txCtx, `
				UPDATE handoffs
				SET state = 'abandoned',
				    due_at = NULL,
				    abandoned_at = COALESCE(abandoned_at, $2),
				    seen_at = COALESCE(seen_at, $2),
				    handoff_note = $3,
				    reason = $4,
				    parameters = $5,
				    content_key_id = $6,
				    abandon_cause = COALESCE(abandon_cause, $7)
				WHERE id = $1
				RETURNING deposited_at IS NOT NULL
			`, row.id, now, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, string(cause)).Scan(&isDeposited); err != nil {
				return err
			}
			if isDeposited && cause == domain.HandoffAbandonSessionEnded {
				if err := sayHandoffCancelled(txCtx, pool, crypto, sessionID, row.id, now); err != nil {
					return err
				}
			}
			affected++
		}
		return freeEndedSeats(txCtx, &CrewRepo{pool: pool, crypto: crypto}, now, sessionID)
	})
	return affected, err
}

func abandonHandoffTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	crypto contentCrypto,
	whereSQL string,
	whereArgs []any,
	cause domain.HandoffAbandonCause,
	reason *string,
	now time.Time,
) (lockedHandoffRow, bool, error) {
	var (
		matched lockedHandoffRow
		found   bool
	)
	err := withinTxIfNeeded(ctx, pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, pool)
		row, ok, err := crypto.lockHandoffForUpdate(txCtx, q, whereSQL, whereArgs...)
		if err != nil || !ok {
			return err
		}
		sealed, err := crypto.sealHandoffFields(row.ownerUserID, row.keyID, row.handoffNote, reason, row.parameters)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE handoffs
			SET state = 'abandoned',
			    handoff_note = $2,
			    reason = $3,
			    parameters = $4,
			    content_key_id = $5,
			    abandoned_at = $6,
			    due_at = NULL,
			    abandon_cause = $7
			WHERE id = $1
		`, row.id, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, now, string(cause)); err != nil {
			return err
		}
		matched = row
		found = true
		return freeEndedSeats(txCtx, &CrewRepo{pool: pool, crypto: crypto}, now, row.sessionID)
	})
	return matched, found, err
}

func mergeJSONObject(base, patch []byte) ([]byte, error) {
	obj := make(map[string]json.RawMessage)
	if len(base) > 0 {
		if err := json.Unmarshal(base, &obj); err != nil {
			return nil, fmt.Errorf("decode base json object: %w", err)
		}
		if obj == nil {
			obj = make(map[string]json.RawMessage)
		}
	}
	if len(patch) > 0 {
		var patchObj map[string]json.RawMessage
		if err := json.Unmarshal(patch, &patchObj); err != nil {
			return nil, fmt.Errorf("decode patch json object: %w", err)
		}
		for k, v := range patchObj {
			obj[k] = v
		}
	}
	return json.Marshal(obj)
}

func mergeJSONObjectKey(base []byte, key string, value any) ([]byte, error) {
	rawVal, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode json value for %q: %w", key, err)
	}
	obj := make(map[string]json.RawMessage)
	if len(base) > 0 {
		if err := json.Unmarshal(base, &obj); err != nil {
			return nil, fmt.Errorf("decode base json object: %w", err)
		}
		if obj == nil {
			obj = make(map[string]json.RawMessage)
		}
	}
	obj[key] = rawVal
	return json.Marshal(obj)
}

func deleteJSONObjectKey(base []byte, key string) ([]byte, error) {
	obj := make(map[string]json.RawMessage)
	if len(base) > 0 {
		if err := json.Unmarshal(base, &obj); err != nil {
			return nil, fmt.Errorf("decode base json object: %w", err)
		}
		if obj == nil {
			obj = make(map[string]json.RawMessage)
		}
	}
	delete(obj, key)
	return json.Marshal(obj)
}
