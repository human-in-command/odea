package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

// deliverySessionMeta is what the credit of one session is judged on, with the
// delivery state it completes.
type deliverySessionMeta struct {
	state          *domain.DeliverySessionState
	adapter        string
	agentType      string
	model          string
	toolAccountID  *int64
	installationID *int64
}

// ownerDeliveryCredit is the credit of one owner's accounts.
type ownerDeliveryCredit struct {
	accounts []domain.ToolAccount
	board    domain.CreditBoard
}

// applyDeliveryCredit sets Suspended, CreditPaused and CreditPausedUntil on each
// state. The rule is domain.CreditBoard.DeliveryCreditOf; the installations are only
// read when an account of the owner is suspended or out of credit.
func (r *OrchestrationRepo) applyDeliveryCredit(ctx context.Context, metas []deliverySessionMeta) error {
	now := r.nowUTC()
	owners := distinctIDs(metas, func(m deliverySessionMeta) int64 { return m.state.OwnerUserID })
	if len(owners) == 0 {
		return nil
	}
	q := QuerierFromContext(ctx, r.pool)
	credit, err := loadDeliveryCredit(ctx, q, owners, now)
	if err != nil || len(credit) == 0 {
		return err
	}
	machines := distinctIDs(metas, func(m deliverySessionMeta) int64 {
		if _, ok := credit[m.state.OwnerUserID]; !ok {
			return 0
		}
		return m.state.MachineID
	})
	installations, err := loadDeliveryInstallations(ctx, q, machines)
	if err != nil {
		return err
	}
	markDeliveryCredit(metas, credit, installations, now)
	return nil
}

// distinctIDs lists the positive ids read from metas, each once.
func distinctIDs(metas []deliverySessionMeta, id func(deliverySessionMeta) int64) []int64 {
	seen := make(map[int64]bool, len(metas))
	out := make([]int64, 0, len(metas))
	for _, m := range metas {
		if v := id(m); v > 0 && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func markDeliveryCredit(metas []deliverySessionMeta, credit map[int64]ownerDeliveryCredit, installations []domain.Installation, now time.Time) {
	for _, m := range metas {
		owner, ok := credit[m.state.OwnerUserID]
		if !ok {
			continue
		}
		held := owner.board.DeliveryCreditOf(domain.CreditSession{
			ToolAccountID:  m.toolAccountID,
			InstallationID: m.installationID,
			MachineID:      m.state.MachineID,
			Tool:           domain.SessionTool(m.adapter, m.agentType),
			Model:          m.model,
		}, installations, owner.accounts, now)
		m.state.Suspended = held.Suspended
		if held.Exhausted == nil {
			continue
		}
		m.state.CreditPaused = true
		if held.Exhausted.ResetsAt != nil {
			resetAt := held.Exhausted.ResetsAt.UTC()
			m.state.CreditPausedUntil = &resetAt
		}
	}
}

// loadDeliveryCredit reads the accounts of these owners with their suspension and
// their exhausted windows, in one query. An owner nothing holds back is absent.
func loadDeliveryCredit(ctx context.Context, q Querier, ownerIDs []int64, now time.Time) (map[int64]ownerDeliveryCredit, error) {
	rows, err := q.Query(ctx, `
		SELECT ta.owner_user_id, ta.id, lower(ta.provider), ta.type, ta.billing_tier,
		       COALESCE(ta.billing_tier_override, ''), tool_account_capabilities(ta.id, ta.capabilities),
		       COALESCE(tas.state = 'confirmed', FALSE),
		       COALESCE(tas.state = 'excluded', FALSE),
		       CASE WHEN tas.state = 'confirmed' AND tas.switches_sessions THEN tas.decided_at END,
		       q.scope, q.window_name, q.utilization, q.resets_at, q.measured_at,
		       `+accountReadingsSQL+`
		FROM tool_accounts ta
		LEFT JOIN tool_account_choices tas
		       ON tas.tool_account_id = ta.id AND tas.kind = 'suspended'
		LEFT JOIN quotas q
		       ON q.tool_account_id = ta.id
		      AND q.utilization IS NOT NULL
		      AND q.utilization >= $2
		      AND q.measured_at >= $3
		      AND (q.resets_at IS NULL OR q.resets_at > $4)
		WHERE ta.owner_user_id = ANY($1::bigint[])
		  AND ta.ended_at IS NULL
		ORDER BY ta.id ASC, q.id ASC
	`, ownerIDs, domain.WallThreshold, now.Add(-domain.CreditMeasureMaxAge), now)
	if err != nil {
		return nil, fmt.Errorf("load delivery credit: %w", err)
	}
	defer rows.Close()

	accounts := make(map[int64][]domain.ToolAccount)
	windows := make(map[int64][]domain.QuotaWindow)
	for rows.Next() {
		var (
			acc                  domain.ToolAccount
			tier, tierOverride   string
			scope, windowName    *string
			utilization          *float64
			resetsAt, measuredAt *time.Time
			readings             accountReadings
		)
		if err := rows.Scan(
			&acc.OwnerUserID, &acc.ID, &acc.Provider, &acc.Type, &tier, &tierOverride, &acc.Capabilities,
			&acc.Suspended, &acc.Resumed, &acc.SwitchesSessionsSince,
			&scope, &windowName, &utilization, &resetsAt, &measuredAt,
			&readings.ShareRead, &readings.Shareless, &readings.UnusedCredit, &readings.AtZero,
		); err != nil {
			return nil, fmt.Errorf("scan delivery credit: %w", err)
		}
		acc.BillingTier, acc.BillingTierOverride = domain.BillingTier(tier), domain.BillingTier(tierOverride)
		acc = readings.mark(acc)
		owned := accounts[acc.OwnerUserID]
		if len(owned) == 0 || owned[len(owned)-1].ID != acc.ID {
			accounts[acc.OwnerUserID] = append(owned, acc)
		}
		if scope != nil && windowName != nil && measuredAt != nil {
			windows[acc.OwnerUserID] = append(windows[acc.OwnerUserID], domain.QuotaWindow{
				ToolAccountID: acc.ID, Scope: *scope, WindowName: *windowName,
				Utilization: utilization, ResetsAt: resetsAt, MeasuredAt: *measuredAt,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate delivery credit: %w", err)
	}
	out := make(map[int64]ownerDeliveryCredit)
	for ownerID, owned := range accounts {
		held := append(windows[ownerID], domain.BackoffQuotaWindows(owned, now)...)
		if board := domain.NewCreditBoard(owned, held, nil, now); !board.Quiet() {
			out[ownerID] = ownerDeliveryCredit{accounts: owned, board: board}
		}
	}
	return out, nil
}

// loadDeliveryInstallations reads what names the account of a session: the
// installations of these machines, their linked accounts, and whether their tool runs
// several at once.
func loadDeliveryInstallations(ctx context.Context, q Querier, machineIDs []int64) ([]domain.Installation, error) {
	if len(machineIDs) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `
		SELECT i.id, i.machine_id, i.tool, `+installationPrimaryAccountIDSQL+`,
		       i.parallel_accounts,
		       `+installationAccountLinksSQL+`
		FROM installations i
		WHERE i.machine_id = ANY($1::bigint[])
		ORDER BY i.id ASC
	`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("load delivery installations: %w", err)
	}
	defer rows.Close()
	var out []domain.Installation
	for rows.Next() {
		var (
			inst  domain.Installation
			links []byte
		)
		if err := rows.Scan(&inst.ID, &inst.MachineID, &inst.Tool, &inst.ToolAccountID, &inst.ParallelAccounts, &links); err != nil {
			return nil, fmt.Errorf("scan delivery installation: %w", err)
		}
		if inst.Accounts, err = decodeInstallationAccountLinks(links); err != nil {
			return nil, fmt.Errorf("decode accounts of installation %d: %w", inst.ID, err)
		}
		out = append(out, inst)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate delivery installations: %w", err)
	}
	return out, nil
}

// installationAccountLinksSQL lists the accounts linked to installation i, with the
// models each declares.
const installationAccountLinksSQL = `COALESCE((
		           SELECT json_agg(json_build_object('tool_account_id', ia.tool_account_id, 'is_default', ia.is_default, 'models', ia.models)
		                           ORDER BY ia.is_default DESC, ia.tool_account_id ASC)
		           FROM installation_accounts ia
		           JOIN tool_accounts ta ON ta.id = ia.tool_account_id
		           WHERE ia.installation_id = i.id AND ta.ended_at IS NULL
		       ), '[]'::json)`

func decodeInstallationAccountLinks(raw []byte) ([]domain.InstallationAccount, error) {
	var links []ownerInstAccountRow
	if err := json.Unmarshal(raw, &links); err != nil {
		return nil, err
	}
	var out []domain.InstallationAccount
	for _, l := range links {
		out = append(out, domain.InstallationAccount{
			ToolAccountID: l.ToolAccountID,
			IsDefault:     l.IsDefault,
			Models:        normalizeJSONBytes(l.Models),
		})
	}
	return out, nil
}

// GetOwnerCreditAndSuspensionStates computes Suspended, CreditPaused and
// CreditPausedUntil for an owner's sessions in one query, on the installations the
// caller already read.
func (r *OrchestrationRepo) GetOwnerCreditAndSuspensionStates(
	ctx context.Context,
	ownerUserID int64,
	sessions []toolaccountsports.DeliverySessionCreditInput,
	installations []domain.Installation,
) (map[int64]domain.DeliverySessionState, error) {
	out := make(map[int64]domain.DeliverySessionState, len(sessions))
	if ownerUserID <= 0 || len(sessions) == 0 {
		return out, nil
	}
	now := r.nowUTC()
	credit, err := loadDeliveryCredit(ctx, QuerierFromContext(ctx, r.pool), []int64{ownerUserID}, now)
	if err != nil {
		return nil, err
	}
	states := make([]domain.DeliverySessionState, len(sessions))
	metas := make([]deliverySessionMeta, len(sessions))
	for i, s := range sessions {
		states[i] = domain.DeliverySessionState{SessionID: s.SessionID, MachineID: s.MachineID, OwnerUserID: ownerUserID}
		metas[i] = deliverySessionMeta{
			state:          &states[i],
			adapter:        s.Adapter,
			agentType:      s.AgentType,
			model:          s.Model,
			toolAccountID:  s.ToolAccountID,
			installationID: s.InstallationID,
		}
	}
	markDeliveryCredit(metas, credit, installations, now)
	for _, st := range states {
		out[st.SessionID] = st
	}
	return out, nil
}
