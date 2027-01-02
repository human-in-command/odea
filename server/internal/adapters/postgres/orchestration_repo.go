package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
	launchports "odea/server/internal/ports/launch"
	runtimeports "odea/server/internal/ports/runtime"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

type OrchestrationRepo struct {
	pool       *pgxpool.Pool
	clock      ports.Clock
	secretKeys domain.SecretKeyRing
	crypto     contentCrypto
}

var (
	_ toolaccountsports.ToolAccountRepository          = (*OrchestrationRepo)(nil)
	_ launchports.ToolAccountRepository                = (*OrchestrationRepo)(nil)
	_ toolaccountsports.QuotaArbitrationRepository     = (*OrchestrationRepo)(nil)
	_ launchports.QuotaArbitrationRepository           = (*OrchestrationRepo)(nil)
	_ toolaccountsports.InstallationRepository         = (*OrchestrationRepo)(nil)
	_ launchports.InstallationRepository               = (*OrchestrationRepo)(nil)
	_ toolaccountsports.InstallationAccountsRepository = (*OrchestrationRepo)(nil)
	_ toolaccountsports.LaunchRepository               = (*OrchestrationRepo)(nil)
	_ launchports.LaunchRepository                     = (*OrchestrationRepo)(nil)
	_ launchports.SpawnAttachRepository                = (*OrchestrationRepo)(nil)
	_ launchports.LaunchApprovalRepository             = (*OrchestrationRepo)(nil)
	_ toolaccountsports.ActionRepository               = (*OrchestrationRepo)(nil)
	_ launchports.ActionRepository                     = (*OrchestrationRepo)(nil)
	_ launchports.SpawnActionRepository                = (*OrchestrationRepo)(nil)
	_ handoffports.HandoffCoreRepository               = (*OrchestrationRepo)(nil)
	_ handoffports.HandoffRelayRepository              = (*OrchestrationRepo)(nil)
	_ toolaccountsports.ConnectorConfigRepository      = (*OrchestrationRepo)(nil)
	_ launchports.ConnectorConfigRepository            = (*OrchestrationRepo)(nil)
	_ handoffports.ConnectorTelemetryRepository        = (*OrchestrationRepo)(nil)
	_ runtimeports.PermissionRepository                = (*OrchestrationRepo)(nil)
	_ toolaccountsports.ToolConnectionRepository       = (*OrchestrationRepo)(nil)
	_ launchports.ToolConnectionRepository             = (*OrchestrationRepo)(nil)
	_ runtimeports.ReconnectRepository                 = (*OrchestrationRepo)(nil)
	_ toolaccountsports.MachineTokenRepository         = (*OrchestrationRepo)(nil)
	_ handoffports.DeliveryRepository                  = (*OrchestrationRepo)(nil)
	_ toolaccountsports.DeliveryStateRepository        = (*OrchestrationRepo)(nil)
	_ launchports.DeliveryStateRepository              = (*OrchestrationRepo)(nil)
	_ runtimeports.TurnWaitRepository                  = (*OrchestrationRepo)(nil)
	_ runtimeports.ConnectorDeliveryParityRepository   = (*OrchestrationRepo)(nil)
	_ runtimeports.CompactionLifecycleRepository       = (*OrchestrationRepo)(nil)
	_ toolaccountsports.LevelOverrideRepository        = (*OrchestrationRepo)(nil)
	_ toolaccountsports.OrchestrationLevelRepository   = (*OrchestrationRepo)(nil)
	_ launchports.AuthzRepository                      = (*OrchestrationRepo)(nil)
	_ ports.ProjectMarksRepository                     = (*OrchestrationRepo)(nil)
	_ ports.ThreadZDRRepository                        = (*OrchestrationRepo)(nil)
)

func NewOrchestrationRepo(pool *pgxpool.Pool) *OrchestrationRepo {
	return &OrchestrationRepo{pool: pool}
}

// Only for deterministic tests: the clock drives CreditPaused freshness and reset boundaries.
func (r *OrchestrationRepo) WithClock(c ports.Clock) *OrchestrationRepo {
	r.clock = c
	return r
}

func (r *OrchestrationRepo) WithSecretKeys(ring domain.SecretKeyRing) *OrchestrationRepo {
	if r == nil {
		return nil
	}
	r.secretKeys = ring
	r.crypto.ring = ring
	return r
}

func (r *OrchestrationRepo) WithContentEncryption(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) *OrchestrationRepo {
	if r == nil {
		return nil
	}
	r.WithSecretKeys(ring)
	r.crypto.configure(mode, ring)
	return r
}

func (r *OrchestrationRepo) nowUTC() time.Time {
	if r != nil && r.clock != nil {
		return r.clock.Now().UTC()
	}
	return time.Now().UTC()
}

func nullableText(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

func nullableJSON(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	return b
}

func (r *OrchestrationRepo) IsToolAccountEnded(ctx context.Context, accountID int64) (bool, error) {
	if accountID <= 0 {
		return false, nil
	}
	var ended bool
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM tool_accounts WHERE id = $1 AND ended_at IS NOT NULL)
	`, accountID).Scan(&ended)
	if err != nil {
		return false, fmt.Errorf("check tool account ended %d: %w", accountID, err)
	}
	return ended, nil
}

const upsertToolAccountSQL = `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, billing_tier, preferred_tool, capabilities, key,
		                           access_mode, credential_custody, credential_state)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $10, $11, $12)
		ON CONFLICT (owner_user_id, key) DO UPDATE
		SET provider = CASE WHEN tool_accounts.ended_at IS NULL THEN EXCLUDED.provider ELSE tool_accounts.provider END,
		    label = CASE WHEN tool_accounts.ended_at IS NULL THEN EXCLUDED.label ELSE tool_accounts.label END,
		    type = CASE WHEN tool_accounts.ended_at IS NULL THEN EXCLUDED.type ELSE tool_accounts.type END,
		    billing_tier = CASE WHEN tool_accounts.ended_at IS NULL AND $9 THEN EXCLUDED.billing_tier ELSE tool_accounts.billing_tier END,
		    preferred_tool = CASE WHEN tool_accounts.ended_at IS NULL THEN COALESCE(EXCLUDED.preferred_tool, tool_accounts.preferred_tool) ELSE tool_accounts.preferred_tool END,
		    capabilities = COALESCE(CASE WHEN tool_accounts.ended_at IS NULL THEN EXCLUDED.capabilities END, tool_accounts.capabilities),
		    access_mode = CASE WHEN tool_accounts.ended_at IS NULL AND tool_accounts.credential_custody IS DISTINCT FROM 'odea_managed' THEN EXCLUDED.access_mode ELSE tool_accounts.access_mode END,
		    credential_custody = CASE WHEN tool_accounts.ended_at IS NULL AND tool_accounts.credential_custody IS DISTINCT FROM 'odea_managed' THEN EXCLUDED.credential_custody ELSE tool_accounts.credential_custody END,
		    credential_state = CASE WHEN tool_accounts.credential_custody IN ('odea_managed', EXCLUDED.credential_custody) THEN tool_accounts.credential_state ELSE EXCLUDED.credential_state END
		RETURNING id, owner_user_id, provider, label, type, billing_tier, billing_tier_override, billing_tier_override_at, preferred_tool, prompt_cache_ttl, capabilities, key, ended_at, COALESCE(ended_by, ''), created_at,
		          COALESCE(access_mode, ''), COALESCE(credential_custody, ''), COALESCE(credential_state, ''), (xmax = 0)
`

const seedManualOnlySQL = `
		INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_at, decided_by)
		VALUES ($1, 'manual_only', 'confirmed', $2, 'odea')
`

func (r *OrchestrationRepo) UpsertToolAccount(ctx context.Context, acc domain.ToolAccount) (domain.ToolAccount, error) {
	// One rule, applied where every account input goes through: a local
	// account's provider is "local", never the endpoint's id.
	acc = domain.NormalizeToolAccount(acc)
	// A key that carries an alias reaches the account it was merged into.
	if target, ok, err := r.aliasedToolAccount(ctx, acc.OwnerUserID, acc.Key); err != nil {
		return domain.ToolAccount{}, err
	} else if ok {
		return target, nil
	}
	accType := strings.ToLower(strings.TrimSpace(acc.Type))
	if !domain.IsValidAccountType(accType) {
		accType = domain.AccountTypeSubscription
	}
	acc.Type = accType
	declared := domain.WithSubscriptionAccess(acc)
	tier := domain.NormalizeBillingTier(acc.BillingTier, accType)
	document, pauses := acc.Capabilities, domain.AccountPauses{}
	if len(document) > 0 {
		document, pauses = domain.SplitAccountPauses(document)
	}
	var (
		out                 domain.ToolAccount
		billingTier         domain.BillingTier
		billingTierOverride *domain.BillingTier
		preferredTool       *string
		promptCacheTTL      *string
		inserted            bool
	)
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := querier.QueryRow(txCtx, upsertToolAccountSQL, acc.OwnerUserID, acc.Provider, acc.Label, accType, string(tier),
			nullableText(acc.PreferredTool), nullableJSON(document), acc.Key, strings.TrimSpace(string(acc.BillingTier)) != "",
			string(declared.AccessMode), string(declared.CredentialCustody), string(declared.CredentialState)).Scan(
			&out.ID, &out.OwnerUserID, &out.Provider, &out.Label, &out.Type,
			&billingTier, &billingTierOverride, &out.BillingTierOverrideAt, &preferredTool, &promptCacheTTL, &out.Capabilities, &out.Key, &out.EndedAt, &out.EndedBy, &out.CreatedAt,
			&out.AccessMode, &out.CredentialCustody, &out.CredentialState, &inserted,
		); err != nil {
			return err
		}
		if out.EndedAt == nil && len(document) > 0 {
			if err := writeAccountPauses(txCtx, querier, out.ID, pauses); err != nil {
				return err
			}
		}
		if inserted && domain.IsAPIAccount(out) {
			if _, err := querier.Exec(txCtx, seedManualOnlySQL, out.ID, r.nowUTC()); err != nil {
				return fmt.Errorf("seed manual_only: %w", err)
			}
		}
		capabilities, err := readAccountCapabilities(txCtx, querier, out.ID)
		if err != nil {
			return err
		}
		out.Capabilities = capabilities
		out, err = markAccountRemainder(txCtx, querier, out)
		return err
	})
	if err != nil {
		return domain.ToolAccount{}, fmt.Errorf("upsert tool account %q: %w", acc.Key, err)
	}
	out.BillingTier = domain.NormalizeBillingTier(billingTier, out.Type)
	if billingTierOverride != nil {
		out.BillingTierOverride = domain.BillingTier(strings.ToLower(strings.TrimSpace(string(*billingTierOverride))))
	}
	if preferredTool != nil {
		out.PreferredTool = *preferredTool
	}
	if promptCacheTTL != nil {
		out.PromptCacheTTL = domain.CacheWriteTTL(*promptCacheTTL)
	}
	out.ManualOnly = acc.ManualOnly || (inserted && domain.IsAPIAccount(out))
	out.Suspended = acc.Suspended
	out.AutoPick = acc.AutoPick
	return out, nil
}

func (r *OrchestrationRepo) ListToolAccountsByOwner(ctx context.Context, ownerUserID int64) ([]domain.ToolAccount, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT ta.id, ta.owner_user_id, ta.provider, ta.label, ta.type,
		       ta.billing_tier, COALESCE(ta.billing_tier_override, ''), ta.billing_tier_override_at,
		       COALESCE(ta.preferred_tool, ''),
		       COALESCE(ta.prompt_cache_ttl, ''),
		       tool_account_capabilities(ta.id, ta.capabilities), ta.key, ta.created_at,
		       COALESCE(tac.state = 'confirmed', FALSE) AS manual_only,
		       COALESCE(tas.state = 'confirmed', FALSE) AS suspended,
		       COALESCE(tas.state = 'excluded', FALSE) AS resumed,
		       CASE WHEN tas.state = 'confirmed' AND tas.switches_sessions THEN tas.decided_at END,
		       CASE tazdr.state WHEN 'confirmed' THEN 'yes' WHEN 'excluded' THEN 'no' ELSE '' END,
		       COALESCE(tasup.state = 'confirmed', FALSE) AS supervised,
		       COALESCE(taap.state, '') AS auto_pick_state,
		       COALESCE(ta.access_mode, ''), COALESCE(ta.credential_custody, ''), COALESCE(ta.credential_state, ''),
		       `+accountReadingsSQL+`
		FROM tool_accounts ta
		LEFT JOIN tool_account_choices tac
		       ON tac.tool_account_id = ta.id AND tac.kind = 'manual_only'
		LEFT JOIN tool_account_choices tas
		       ON tas.tool_account_id = ta.id AND tas.kind = 'suspended'
		LEFT JOIN tool_account_choices tazdr
		       ON tazdr.tool_account_id = ta.id AND tazdr.kind = 'zdr'
		LEFT JOIN tool_account_choices tasup
		       ON tasup.tool_account_id = ta.id AND tasup.kind = 'supervised'
		LEFT JOIN tool_account_choices taap
		       ON taap.tool_account_id = ta.id AND taap.kind = 'auto_pick'
		WHERE ta.owner_user_id = $1 AND ta.ended_at IS NULL
		ORDER BY ta.id ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list tool accounts for owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()

	out := make([]domain.ToolAccount, 0)
	autoPickByID := make(map[int64]string)
	readingsByID := make(map[int64]accountReadings)
	ids := make([]int64, 0)
	for rows.Next() {
		var (
			ta                  domain.ToolAccount
			billingTier         domain.BillingTier
			billingTierOverride domain.BillingTier
			autoPickState       string
			readings            accountReadings
		)
		if err := rows.Scan(
			&ta.ID, &ta.OwnerUserID, &ta.Provider, &ta.Label, &ta.Type,
			&billingTier, &billingTierOverride, &ta.BillingTierOverrideAt, &ta.PreferredTool, &ta.PromptCacheTTL,
			&ta.Capabilities, &ta.Key, &ta.CreatedAt, &ta.ManualOnly, &ta.Suspended, &ta.Resumed,
			&ta.SwitchesSessionsSince, &ta.ZDR, &ta.Supervised, &autoPickState,
			&ta.AccessMode, &ta.CredentialCustody, &ta.CredentialState,
			&readings.ShareRead, &readings.Shareless, &readings.UnusedCredit, &readings.AtZero,
			&readings.CreditPerMonthUSD, &readings.CreditRenewsOn,
		); err != nil {
			return nil, fmt.Errorf("scan tool account: %w", err)
		}
		ta.BillingTier = domain.NormalizeBillingTier(billingTier, ta.Type)
		ta.BillingTierOverride = domain.BillingTier(strings.ToLower(strings.TrimSpace(string(billingTierOverride))))
		autoPickByID[ta.ID] = autoPickState
		readingsByID[ta.ID] = readings
		ids = append(ids, ta.ID)
		out = append(out, domain.WithSubscriptionAccess(ta))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tool accounts: %w", err)
	}
	allowancesByID, err := loadAllowancesByAccountIDs(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Allowances = allowancesByID[out[i].ID]
		out[i] = readingsByID[out[i].ID].mark(out[i])
		out[i].AutoPick = domain.EffectiveAutoPick(autoPickByID[out[i].ID])
	}
	return out, nil
}

func (r *OrchestrationRepo) GetToolAccountByOwnerAndProvider(ctx context.Context, ownerUserID int64, provider string) (domain.ToolAccount, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		ta                  domain.ToolAccount
		billingTier         domain.BillingTier
		billingTierOverride domain.BillingTier
		autoPickState       string
		readings            accountReadings
	)
	err := q.QueryRow(ctx, `
		SELECT ta.id, ta.owner_user_id, ta.provider, ta.label, ta.type,
		       ta.billing_tier, COALESCE(ta.billing_tier_override, ''), ta.billing_tier_override_at,
		       COALESCE(ta.preferred_tool, ''),
		       COALESCE(ta.prompt_cache_ttl, ''),
		       tool_account_capabilities(ta.id, ta.capabilities), ta.key, ta.created_at,
		       COALESCE(tac.state = 'confirmed', FALSE) AS manual_only,
		       COALESCE(tas.state = 'confirmed', FALSE) AS suspended,
		       COALESCE(tas.state = 'excluded', FALSE) AS resumed,
		       CASE tazdr.state WHEN 'confirmed' THEN 'yes' WHEN 'excluded' THEN 'no' ELSE '' END,
		       COALESCE(tasup.state = 'confirmed', FALSE) AS supervised,
		       COALESCE(taap.state, '') AS auto_pick_state,
		       COALESCE(ta.access_mode, ''), COALESCE(ta.credential_custody, ''), COALESCE(ta.credential_state, ''),
		       `+accountReadingsSQL+`
		FROM tool_accounts ta
		LEFT JOIN tool_account_choices tac
		       ON tac.tool_account_id = ta.id AND tac.kind = 'manual_only'
		LEFT JOIN tool_account_choices tas
		       ON tas.tool_account_id = ta.id AND tas.kind = 'suspended'
		LEFT JOIN tool_account_choices tazdr
		       ON tazdr.tool_account_id = ta.id AND tazdr.kind = 'zdr'
		LEFT JOIN tool_account_choices tasup
		       ON tasup.tool_account_id = ta.id AND tasup.kind = 'supervised'
		LEFT JOIN tool_account_choices taap
		       ON taap.tool_account_id = ta.id AND taap.kind = 'auto_pick'
		WHERE ta.owner_user_id = $1 AND lower(ta.provider) = lower($2) AND ta.ended_at IS NULL
		ORDER BY
			CASE WHEN EXISTS (
				SELECT 1
				FROM installation_accounts ia
				JOIN installations i ON i.id = ia.installation_id
				JOIN machines m ON m.id = i.machine_id
				WHERE m.retired_at IS NULL
				  AND ia.tool_account_id = ta.id
			) THEN 0 ELSE 1 END ASC,
			ta.id ASC
		LIMIT 1
	`, ownerUserID, provider).Scan(
		&ta.ID, &ta.OwnerUserID, &ta.Provider, &ta.Label, &ta.Type,
		&billingTier, &billingTierOverride, &ta.BillingTierOverrideAt, &ta.PreferredTool, &ta.PromptCacheTTL,
		&ta.Capabilities, &ta.Key, &ta.CreatedAt, &ta.ManualOnly, &ta.Suspended, &ta.Resumed, &ta.ZDR, &ta.Supervised, &autoPickState,
		&ta.AccessMode, &ta.CredentialCustody, &ta.CredentialState,
		&readings.ShareRead, &readings.Shareless, &readings.UnusedCredit, &readings.AtZero,
		&readings.CreditPerMonthUSD, &readings.CreditRenewsOn,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ToolAccount{}, domain.ErrNotFound
		}
		return domain.ToolAccount{}, fmt.Errorf("get tool account for owner %d provider %q: %w", ownerUserID, provider, err)
	}
	ta.BillingTier = domain.NormalizeBillingTier(billingTier, ta.Type)
	ta.BillingTierOverride = domain.BillingTier(strings.ToLower(strings.TrimSpace(string(billingTierOverride))))
	ta.AutoPick = domain.EffectiveAutoPick(autoPickState)
	return readings.mark(domain.WithSubscriptionAccess(ta)), nil
}

func (r *OrchestrationRepo) UpsertQuota(ctx context.Context, ownerUserID int64, qw domain.QuotaWindow) (domain.QuotaWindow, error) {
	q := QuerierFromContext(ctx, r.pool)
	reliability := strings.TrimSpace(qw.Reliability)
	if reliability == "" {
		reliability = "observed"
	}
	source := strings.TrimSpace(qw.Source)
	if source == "" {
		source = "connector"
	}
	var (
		out     domain.QuotaWindow
		machine *string
	)
	err := q.QueryRow(ctx, `
		INSERT INTO quotas (
			tool_account_id, scope, window_name, utilization, resets_at,
			measured_at, source, reliability, machine, used_count, limit_count, starts_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (tool_account_id, scope, window_name) DO UPDATE
		SET utilization = EXCLUDED.utilization,
		    resets_at = EXCLUDED.resets_at,
		    measured_at = EXCLUDED.measured_at,
		    source = EXCLUDED.source,
		    reliability = EXCLUDED.reliability,
		    machine = EXCLUDED.machine,
		    used_count = EXCLUDED.used_count,
		    limit_count = EXCLUDED.limit_count,
		    starts_at = EXCLUDED.starts_at
		RETURNING id, tool_account_id, scope, window_name, utilization,
		          resets_at, measured_at, source, reliability, machine, used_count, limit_count, starts_at
	`, qw.ToolAccountID, qw.Scope, qw.WindowName, qw.Utilization, qw.ResetsAt,
		qw.MeasuredAt, source, reliability, nullableText(qw.Machine), qw.Used, qw.Limit, qw.StartsAt).Scan(
		&out.ID, &out.ToolAccountID, &out.Scope, &out.WindowName, &out.Utilization,
		&out.ResetsAt, &out.MeasuredAt, &out.Source, &out.Reliability, &machine, &out.Used, &out.Limit, &out.StartsAt,
	)
	if err != nil {
		return domain.QuotaWindow{}, fmt.Errorf("upsert quota window %s/%s: %w", qw.Scope, qw.WindowName, err)
	}
	if machine != nil {
		out.Machine = *machine
	}
	if qw.Unattributed {
		return out, nil
	}

	if _, err := q.Exec(ctx, `
		INSERT INTO quota_history (
			owner_user_id, tool_account_id, scope, window_name,
			utilization, resets_at, measured_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, ownerUserID, out.ToolAccountID, out.Scope, out.WindowName,
		out.Utilization, out.ResetsAt, out.MeasuredAt); err != nil {
		return domain.QuotaWindow{}, fmt.Errorf("append quota history: %w", err)
	}
	return out, nil
}

func (r *OrchestrationRepo) ListQuotasByOwner(ctx context.Context, ownerUserID int64) ([]domain.QuotaWindow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT q.id, q.tool_account_id, q.scope, q.window_name, q.utilization,
		       q.resets_at, q.measured_at, q.source, q.reliability, q.machine,
		       q.used_count, q.limit_count, q.starts_at
		FROM quotas q
		JOIN tool_accounts ta ON ta.id = q.tool_account_id
		WHERE ta.owner_user_id = $1 AND ta.ended_at IS NULL
		ORDER BY q.tool_account_id ASC, q.scope ASC, q.window_name ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list quotas for owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()

	out := make([]domain.QuotaWindow, 0)
	for rows.Next() {
		var (
			qw      domain.QuotaWindow
			machine *string
		)
		if err := rows.Scan(
			&qw.ID, &qw.ToolAccountID, &qw.Scope, &qw.WindowName, &qw.Utilization,
			&qw.ResetsAt, &qw.MeasuredAt, &qw.Source, &qw.Reliability, &machine,
			&qw.Used, &qw.Limit, &qw.StartsAt,
		); err != nil {
			return nil, fmt.Errorf("scan quota window: %w", err)
		}
		if machine != nil {
			qw.Machine = *machine
		}
		out = append(out, qw)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate quota windows: %w", err)
	}
	return out, nil
}

func (r *OrchestrationRepo) ListOpenSessionsForArbitration(ctx context.Context, ownerUserID int64) ([]domain.ArbitrationSession, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		WITH open_sessions AS MATERIALIZED (
			SELECT s.id,
			       COALESCE(s.adapter, '') AS adapter,
			       COALESCE(a.agent_type, '') AS agent_type,
			       COALESCE(s.model, '') AS model,
			       s.started_at,
			       m.id AS machine_id,
			       s.tool_account_id
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE m.owner_user_id = $1
			  AND m.retired_at IS NULL
			  AND a.agent_type <> 'human'
			  AND s.ended_at IS NULL
		),
		last_own_messages AS (
			SELECT msg.author_session AS session_id,
			       MAX(msg.created_at) AS last_own_message_at
			FROM messages msg
			WHERE msg.author_session = ANY(ARRAY(SELECT id FROM open_sessions))
			  AND msg.deleted_at IS NULL
			  AND msg.kind <> 'system'
			GROUP BY msg.author_session
		)
		SELECT os.id, os.adapter, os.agent_type, os.model, os.started_at,
		       lom.last_own_message_at, os.machine_id, os.tool_account_id
		FROM open_sessions os
		LEFT JOIN last_own_messages lom ON lom.session_id = os.id
		ORDER BY os.id ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list open sessions for arbitration for owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()

	out := make([]domain.ArbitrationSession, 0)
	for rows.Next() {
		var s domain.ArbitrationSession
		if err := rows.Scan(
			&s.SessionID, &s.Adapter, &s.AgentType,
			&s.Model, &s.StartedAt, &s.LastOwnMessageAt, &s.MachineID, &s.ToolAccountID,
		); err != nil {
			return nil, fmt.Errorf("scan arbitration session: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate arbitration sessions: %w", err)
	}
	return out, nil
}

func (r *OrchestrationRepo) CountOpenSessionsByAccount(ctx context.Context, ownerUserID int64) (map[int64]int, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.tool_account_id, COUNT(*)::int
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE m.owner_user_id = $1
		  AND m.retired_at IS NULL
		  AND a.agent_type <> 'human'
		  AND s.ended_at IS NULL
		  AND s.tool_account_id IS NOT NULL
		  AND s.tool_account_id > 0
		GROUP BY s.tool_account_id
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("count open sessions by account for owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()

	counts := make(map[int64]int)
	for rows.Next() {
		var (
			accountID int64
			count     int
		)
		if err := rows.Scan(&accountID, &count); err != nil {
			return nil, fmt.Errorf("scan open session count by account: %w", err)
		}
		counts[accountID] = count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate open session counts by account: %w", err)
	}
	return counts, nil
}

func (r *OrchestrationRepo) GetUserAutoSwitchOnUnavailable(ctx context.Context, userID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var enabled bool
	err := q.QueryRow(ctx, `
		SELECT auto_switch_on_unavailable
		FROM users
		WHERE id = $1
	`, userID).Scan(&enabled)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.DefaultAutoSwitchOnUnavailable, nil
		}
		return false, fmt.Errorf("get auto_switch_on_unavailable for user %d: %w", userID, err)
	}
	return enabled, nil
}
