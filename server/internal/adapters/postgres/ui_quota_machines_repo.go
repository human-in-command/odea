package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func (r *UIRepo) ListUIQuotaMachines(ctx context.Context, userID int64) ([]uiports.UIQuotaMachineRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT m.id, m.name,
		       GREATEST(
		           (SELECT MAX(o.measured_at) FROM installations o WHERE o.machine_id = m.id),
		           (SELECT MAX(mt.last_used_at) FROM machine_tokens mt
		             WHERE mt.machine_id = m.id AND mt.revoked_at IS NULL)),
		       COALESCE((
		           SELECT json_agg(json_build_object(
		               'id', i.id, 'tool', i.tool, 'capabilities', i.capabilities,
		               'tool_account_id', `+installationPrimaryAccountIDSQL+`,
		               'accounts', COALESCE((
		                   SELECT json_agg(json_build_object(
		                       'tool_account_id', ia.tool_account_id, 'max_slots', ia.max_slots,
		                       'available_slots', ia.available_slots, 'measured_at', ia.measured_at,
		                       'available', ia.available, 'status', COALESCE(ia.status, '')
		                   ))
		                   FROM installation_accounts ia
		                   WHERE ia.installation_id = i.id
		               ), '[]'::json)
		           ) ORDER BY i.tool ASC, i.id ASC)
		           FROM installations i
		           WHERE i.machine_id = m.id
		       ), '[]'::json),
		       COALESCE((
		           SELECT json_agg(json_build_object(
		               'tool_account_id', a.tool_account_id, 'state', a.state,
		               'reason_code', COALESCE(a.reason_code, ''), 'source', COALESCE(a.source, ''),
		               'local_conflict', a.local_conflict, 'checked_at', a.checked_at
		           ))
		           FROM machine_account_access a
		           JOIN tool_accounts ta ON ta.id = a.tool_account_id AND ta.owner_user_id = $1
		           WHERE a.machine_id = m.id
		       ), '[]'::json),
		       COALESCE((
		           SELECT json_agg(json_build_object(
		               'kind', ic.kind, 'key', ic.key, 'state', ic.state, 'decided_at', ic.decided_at
		           ))
		           FROM inventory_choices ic
		           WHERE ic.machine_id = m.id AND ic.kind IN ('tool_account', 'compte')
		       ), '[]'::json)
		FROM machines m
		WHERE m.owner_user_id = $1 AND m.retired_at IS NULL
		ORDER BY m.name ASC, m.id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list quota machines: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIQuotaMachineRow
	for rows.Next() {
		var (
			row                                      uiports.UIQuotaMachineRow
			installationsJSON, seenJSON, choicesJSON []byte
		)
		if err := rows.Scan(&row.MachineID, &row.Name, &row.LastActivityAt, &installationsJSON, &seenJSON, &choicesJSON); err != nil {
			return nil, fmt.Errorf("scan quota machine: %w", err)
		}
		if row.Installations, err = decodeQuotaInstallations(installationsJSON, row.MachineID); err != nil {
			return nil, fmt.Errorf("machine %d: %w", row.MachineID, err)
		}
		if row.Observed, err = decodeObservedAccess(seenJSON, row.MachineID); err != nil {
			return nil, fmt.Errorf("machine %d: %w", row.MachineID, err)
		}
		if row.Choices, err = decodeAccountChoices(choicesJSON); err != nil {
			return nil, fmt.Errorf("machine %d: %w", row.MachineID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate quota machines: %w", err)
	}
	return out, nil
}

type quotaBindingJSONRow struct {
	ToolAccountID  int64      `json:"tool_account_id"`
	MaxSlots       *int       `json:"max_slots"`
	AvailableSlots *int       `json:"available_slots"`
	MeasuredAt     *time.Time `json:"measured_at"`
	Available      *bool      `json:"available"`
	Status         string     `json:"status"`
}

func decodeQuotaInstallations(raw []byte, machineID int64) ([]domain.Installation, error) {
	var parsed []struct {
		ID            int64                 `json:"id"`
		Tool          string                `json:"tool"`
		Capabilities  json.RawMessage       `json:"capabilities"`
		ToolAccountID *int64                `json:"tool_account_id"`
		Accounts      []quotaBindingJSONRow `json:"accounts"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode installations: %w", err)
	}
	var out []domain.Installation
	for _, row := range parsed {
		inst := domain.Installation{
			ID: row.ID, MachineID: machineID, Tool: row.Tool,
			Capabilities: row.Capabilities, ToolAccountID: row.ToolAccountID,
		}
		for _, link := range row.Accounts {
			inst.Accounts = append(inst.Accounts, domain.InstallationAccount{
				InstallationID: row.ID, ToolAccountID: link.ToolAccountID,
				MaxSlots: link.MaxSlots, AvailableSlots: link.AvailableSlots,
				MeasuredAt: link.MeasuredAt, Available: link.Available, Status: link.Status,
			})
		}
		out = append(out, inst)
	}
	return out, nil
}

func decodeObservedAccess(raw []byte, machineID int64) ([]domain.MachineAccountAccess, error) {
	var parsed []struct {
		ToolAccountID int64                   `json:"tool_account_id"`
		State         domain.AccessState      `json:"state"`
		ReasonCode    domain.AccessReasonCode `json:"reason_code"`
		Source        domain.AccessSource     `json:"source"`
		LocalConflict bool                    `json:"local_conflict"`
		CheckedAt     time.Time               `json:"checked_at"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode machine access: %w", err)
	}
	var out []domain.MachineAccountAccess
	for _, row := range parsed {
		out = append(out, domain.MachineAccountAccess{
			MachineID: machineID, ToolAccountID: row.ToolAccountID, State: row.State, ReasonCode: row.ReasonCode,
			Source: row.Source, LocalConflict: row.LocalConflict, CheckedAt: row.CheckedAt,
		})
	}
	return out, nil
}

func decodeAccountChoices(raw []byte) ([]domain.InventoryChoice, error) {
	var parsed []struct {
		Kind      string    `json:"kind"`
		Key       string    `json:"key"`
		State     string    `json:"state"`
		DecidedAt time.Time `json:"decided_at"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode account choices: %w", err)
	}
	var out []domain.InventoryChoice
	for _, row := range parsed {
		out = append(out, domain.InventoryChoice{Kind: row.Kind, Key: row.Key, State: row.State, DecidedAt: row.DecidedAt})
	}
	return out, nil
}
