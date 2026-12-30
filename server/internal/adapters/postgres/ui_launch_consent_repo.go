package postgres

import (
	"context"
	"fmt"
	"time"

	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func consentInstallationsSQL(ownerParam, stateParam string) string {
	return `
		SELECT m.id AS machine_id, m.name AS machine_name, i.id AS installation_id, i.tool,
		       ` + installationPrimaryAccountIDSQL + ` AS account_id,
		       i.capabilities, i.launch_consent_kind, i.launch_consent_state, i.measured_at,
		       GREATEST(
		           (SELECT MAX(o.measured_at) FROM installations o WHERE o.machine_id = m.id),
		           (SELECT MAX(mt.last_used_at) FROM machine_tokens mt
		             WHERE mt.machine_id = m.id AND mt.revoked_at IS NULL)) AS last_activity_at
		FROM installations i
		JOIN machines m ON m.id = i.machine_id
		WHERE m.owner_user_id = ` + ownerParam + ` AND m.retired_at IS NULL
		  AND i.launch_consent_state = ` + stateParam
}

func lastConsentActionsSQL(installationMatch, typeParam string) string {
	return `
		SELECT DISTINCT ON (a.target_installation_id)
		       a.target_installation_id, a.id, a.state, a.finished_at, a.result, a.content_key_id,
		       ` + actionOwnerUserIDSQL("a") + ` AS action_owner_user_id
		FROM actions a
		WHERE a.target_installation_id = ` + installationMatch + ` AND a.type = ` + typeParam + `
		ORDER BY a.target_installation_id, a.id DESC`
}

// ListConsentAwaitingInstallations returns the installations of the user's
// active machines that declare they wait for a consent.
func (r *UIRepo) ListConsentAwaitingInstallations(ctx context.Context, ownerUserID int64) ([]uiports.ConsentInstallationRow, error) {
	rows, err := r.q(ctx).Query(ctx, consentInstallationsSQL("$1", "$2")+`
		ORDER BY m.name ASC, i.tool ASC
	`, ownerUserID, string(apiv3.LaunchConsentRequired))
	if err != nil {
		return nil, fmt.Errorf("query installations awaiting consent: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.ConsentInstallationRow, 0)
	for rows.Next() {
		var (
			row          uiports.ConsentInstallationRow
			consentKind  *string
			consentState *string
		)
		if err := rows.Scan(
			&row.Installation.MachineID, &row.Installation.MachineName, &row.Installation.ID,
			&row.Installation.Tool, &row.Installation.ToolAccountID, &row.Installation.Capabilities,
			&consentKind, &consentState,
			&row.Installation.MeasuredAt, &row.LastActivityAt,
		); err != nil {
			return nil, fmt.Errorf("scan installation awaiting consent: %w", err)
		}
		row.Installation.LaunchConsent = launchConsentFromColumns(consentKind, consentState)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installations awaiting consent: %w", err)
	}
	return out, nil
}

// ListLastConsentActions returns the latest consent action of each installation
// that has one.
func (r *UIRepo) ListLastConsentActions(ctx context.Context, installationIDs []int64) ([]uiports.ConsentActionRow, error) {
	rows, err := r.q(ctx).Query(ctx, lastConsentActionsSQL("ANY($1::bigint[])", "$2")+`
	`, installationIDs, apiv3.ActionLaunchConsentGive)
	if err != nil {
		return nil, fmt.Errorf("query consent actions: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.ConsentActionRow, 0, len(installationIDs))
	for rows.Next() {
		var (
			row         uiports.ConsentActionRow
			keyID       *string
			ownerUserID int64
		)
		if err := rows.Scan(&row.InstallationID, &row.ActionID, &row.State, &row.FinishedAt, &row.Result, &keyID, &ownerUserID); err != nil {
			return nil, fmt.Errorf("scan consent action: %w", err)
		}
		if row.Result, err = r.crypto.openActionJSON(ownerUserID, "result", keyID, row.Result); err != nil {
			return nil, fmt.Errorf("open consent action %d result: %w", row.ActionID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate consent actions: %w", err)
	}
	return out, nil
}

// CreateConsentAction records the owner's consent for the connector to carry
// out. The type is written here and nowhere else (domain.CheckGenericActionType).
func (r *UIRepo) CreateConsentAction(ctx context.Context, installationID int64, requesterHandle string, parameters []byte, now time.Time) (int64, error) {
	q := r.q(ctx)
	sealed, err := r.crypto.sealActionInsert(ctx, q, &installationID, nil, nil, parameters, nil)
	if err != nil {
		return 0, fmt.Errorf("create consent action: %w", err)
	}
	var actionID int64
	err = q.QueryRow(ctx, `
		INSERT INTO actions (
			type, target_installation_id, requester_kind, requester_handle,
			depth, state, parameters, content_key_id, requested_at
		)
		VALUES ($1, $2, 'operator', $3, 1, 'requested', $4, $6, $5)
		RETURNING id
	`, apiv3.ActionLaunchConsentGive, installationID, requesterHandle, nullableJSON(sealed.parameters), now, sealed.keyID).Scan(&actionID)
	if err != nil {
		return 0, fmt.Errorf("create consent action: %w", err)
	}
	return actionID, nil
}
