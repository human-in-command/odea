package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// UpsertConnectorInstallations persists machine tool installations with SemVer
// compatibility evaluation and optional tool account binding.
func (s *Service) UpsertConnectorInstallations(ctx context.Context, actor domain.Actor, items []InstallationItemInput) ([]domain.Installation, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return nil, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may report installations.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	now := s.clock.Now().UTC()
	return s.upsertConnectorInstallationsTx(ctx, actor, items, now)
}

func (s *Service) upsertConnectorInstallationsTx(ctx context.Context, actor domain.Actor, items []InstallationItemInput, now time.Time) ([]domain.Installation, error) {
	out := make([]domain.Installation, 0, len(items))
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		saved, txErr := s.upsertConnectorInstallationsInTx(txCtx, actor, items, now)
		out = saved
		return txErr
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) upsertConnectorInstallationsInTx(txCtx context.Context, actor domain.Actor, items []InstallationItemInput, now time.Time) ([]domain.Installation, error) {
	out := make([]domain.Installation, 0, len(items))
	for _, item := range items {
		tool := strings.TrimSpace(item.Tool)
		if tool == "" {
			return nil, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Each installation must specify a non-empty tool name.",
				"Provide 'tool' for every installation entry.",
				apiv3.FieldProblem{Name: "tool", Problem: "required"},
			)
		}
		accID, instAccounts, err := s.resolveInstallationAccountsInTx(txCtx, actor, item, tool, now)
		if err != nil {
			return nil, err
		}
		saved, err := s.upsertSingleInstallationInTx(txCtx, actor, item, tool, accID, instAccounts, now)
		if err != nil {
			return nil, err
		}
		if err := s.reconcileInstallationProviders(txCtx, actor.UserID, item, tool, now); err != nil {
			return nil, err
		}
		out = append(out, saved)
	}
	return out, nil
}

func (s *Service) resolveInstallationAccountsInTx(txCtx context.Context, actor domain.Actor, item InstallationItemInput, tool string, now time.Time) (*int64, []domain.InstallationAccount, error) {
	if len(item.Accounts) > 0 && actor.UserID > 0 {
		return s.resolveInstallationMultiAccountsInTx(txCtx, actor, item, tool, now)
	}
	accID, err := s.resolveInstallationLegacyAccountInTx(txCtx, actor, item, tool)
	return accID, nil, err
}

func validateInstallationAccountInput(ai InstallationAccountInput, idx int, tool string) (string, string, error) {
	prov := strings.ToLower(strings.TrimSpace(ai.Provider))
	if prov == "" {
		prov = domain.ProviderOfTool(tool)
	}
	if prov == "" {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].provider is required for tool %q.", idx, tool),
			"Provide a non-empty provider for each entry in accounts[].",
			apiv3.FieldProblem{Name: "accounts", Problem: "provider is required"},
		)
	}
	accType := strings.ToLower(strings.TrimSpace(ai.AccountType))
	if accType == "" {
		accType = domain.AccountTypeSubscription
	}
	if !domain.IsValidAccountType(accType) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].account_type %q is invalid.", idx, ai.AccountType),
			"Use subscription, api, or local.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid account_type"},
		)
	}
	if strings.TrimSpace(string(ai.BillingTier)) != "" && !domain.IsValidBillingTier(string(ai.BillingTier)) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].billing_tier %q is invalid.", idx, ai.BillingTier),
			"Use local, free, or paid.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid billing_tier"},
		)
	}
	if ai.MaxSlots != nil && *ai.MaxSlots <= 0 {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].max_slots must be positive.", idx),
			"Provide a positive integer for max_slots or omit it.",
			apiv3.FieldProblem{Name: "accounts", Problem: "max_slots must be positive"},
		)
	}
	if ai.AvailableSlots != nil && *ai.AvailableSlots < 0 {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].available_slots must be non-negative.", idx),
			"Provide a non-negative integer for available_slots or omit it.",
			apiv3.FieldProblem{Name: "accounts", Problem: "available_slots must be non-negative"},
		)
	}
	if !domain.IsValidInstallationAccountStatus(ai.Status) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].status %q is invalid.", idx, ai.Status),
			"Use ready, busy, or offline.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid status"},
		)
	}
	return prov, accType, nil
}

func (s *Service) resolveInstallationAccountInTx(txCtx context.Context, actor domain.Actor, ai InstallationAccountInput, prov, accType string) (domain.ToolAccount, error) {
	key := strings.TrimSpace(ai.AccountKey)
	var acc domain.ToolAccount
	if key == "" {
		if existingAcc, ok := s.soleProviderAccount(txCtx, actor.UserID, prov); ok {
			acc = existingAcc
		}
	}
	if acc.ID != 0 {
		return acc, nil
	}
	tier := domain.BillingTier(strings.TrimSpace(string(ai.BillingTier)))
	if key == "" {
		key = prov + ":default"
		if tier == "" {
			tier = domain.DefaultAccountBillingTier(prov)
		}
	}
	label := strings.TrimSpace(ai.AccountLabel)
	if label == "" {
		label = prov
	}
	return s.stores.ToolAccounts.UpsertToolAccount(txCtx, domain.ToolAccount{
		OwnerUserID: actor.UserID,
		Provider:    prov,
		Label:       label,
		Type:        accType,
		BillingTier: tier,
		Key:         key,
	})
}

// parallelAccountsOfItem is the fact the connector declared on an installation
// item; an item that carries none is unknown.
func parallelAccountsOfItem(item InstallationItemInput) domain.ParallelAccountsFact {
	if item.Capabilities == nil {
		return domain.ParallelAccountsUnknown
	}
	raw, err := json.Marshal(item.Capabilities)
	if err != nil {
		return domain.ParallelAccountsUnknown
	}
	return domain.InstallationParallelAccountsFact(raw)
}

func (s *Service) resolveInstallationMultiAccountsInTx(txCtx context.Context, actor domain.Actor, item InstallationItemInput, tool string, now time.Time) (*int64, []domain.InstallationAccount, error) {
	var accID *int64
	var instAccounts []domain.InstallationAccount
	var resolvedAccounts []domain.ToolAccount
	for idx, ai := range item.Accounts {
		prov, accType, err := validateInstallationAccountInput(ai, idx, tool)
		if err != nil {
			return nil, nil, err
		}
		acc, err := s.resolveInstallationAccountInTx(txCtx, actor, ai, prov, accType)
		if err != nil {
			return nil, nil, err
		}
		// At declaration only a declared "no" refuses: a connector that does not send
		// the fact yet keeps its installation. The 409 for an unknown fact is for a
		// person attaching a second account.
		if declared := parallelAccountsOfItem(item); declared == domain.ParallelAccountsNo {
			if ref := domain.CheckParallelAccountAssignment(tool, declared, resolvedAccounts, acc); ref != nil {
				return nil, nil, ref
			}
		}
		resolvedAccounts = append(resolvedAccounts, acc)
		if accID == nil {
			id := acc.ID
			accID = &id
		}
		var modelsJSON []byte
		if len(ai.Models) > 0 {
			modelsJSON, err = json.Marshal(ai.Models)
			if err != nil {
				return nil, nil, fmt.Errorf("marshal installation account models: %w", err)
			}
		}
		status := strings.ToLower(strings.TrimSpace(ai.Status))
		instAccounts = append(instAccounts, domain.InstallationAccount{
			ToolAccountID:  acc.ID,
			Models:         modelsJSON,
			MaxSlots:       ai.MaxSlots,
			AvailableSlots: ai.AvailableSlots,
			Available:      ai.Available,
			Status:         status,
			Warm:           ai.Warm,
			MeasuredAt:     &now,
		})
	}
	return accID, instAccounts, nil
}

func (s *Service) resolveInstallationLegacyAccountInTx(txCtx context.Context, actor domain.Actor, item InstallationItemInput, tool string) (*int64, error) {
	prov := strings.ToLower(strings.TrimSpace(item.Provider))
	if prov == "" {
		prov = domain.ProviderOfTool(tool)
	}
	if prov == "" || actor.UserID <= 0 {
		return nil, nil
	}
	var accID *int64
	key := strings.TrimSpace(item.AccountKey)
	if key == "" && !domain.IsKeylessProvider(prov) {
		// No credential was reported for a provider that requires one: never
		// create a `<provider>:default` card or bind to another machine's key.
		return nil, nil
	}
	if key == "" {
		if existingAcc, ok := s.soleProviderAccount(txCtx, actor.UserID, prov); ok {
			id := existingAcc.ID
			accID = &id
		}
	}
	if accID != nil {
		return accID, nil
	}
	var tier domain.BillingTier
	if key == "" {
		key = prov + ":default"
		tier = domain.DefaultAccountBillingTier(prov)
	}
	label := strings.TrimSpace(item.AccountLabel)
	if label == "" {
		label = prov
	}
	acc, err := s.stores.ToolAccounts.UpsertToolAccount(txCtx, domain.ToolAccount{
		OwnerUserID: actor.UserID,
		Provider:    prov,
		Label:       label,
		Type:        item.AccountType,
		BillingTier: tier,
		Key:         key,
	})
	if err != nil {
		return nil, err
	}
	id := acc.ID
	return &id, nil
}

// declaredModelList is the model list of an incoming declaration, as declared;
// nil when it has none.
func declaredModelList(declaration map[string]json.RawMessage) []byte {
	doc, err := json.Marshal(declaration)
	if err != nil {
		return nil
	}
	var read struct {
		Models json.RawMessage `json:"models"`
	}
	apiv3.DecodeObject(doc, &read)
	if string(read.Models) == "null" {
		return nil
	}
	return read.Models
}

func marshalInstallationCapsWithCredentialState(raw map[string]json.RawMessage, tool string, accID *int64, instAccounts []domain.InstallationAccount) ([]byte, error) {
	missingCred := accID == nil && len(instAccounts) == 0 && !domain.IsKeylessProvider(domain.ProviderOfTool(tool))
	if len(raw) == 0 {
		if missingCred {
			return []byte(`{"credential_missing":true}`), nil
		}
		return []byte("{}"), nil
	}
	copied := make(map[string]json.RawMessage, len(raw)+1)
	for k, v := range raw {
		if k == "credential_missing" {
			continue
		}
		copied[k] = v
	}
	if missingCred {
		copied["credential_missing"] = json.RawMessage("true")
	}
	b, err := json.Marshal(copied)
	if err != nil {
		return nil, fmt.Errorf("marshal installation capabilities: %w", err)
	}
	return b, nil
}

func (s *Service) upsertSingleInstallationInTx(txCtx context.Context, actor domain.Actor, item InstallationItemInput, tool string, accID *int64, instAccounts []domain.InstallationAccount, now time.Time) (domain.Installation, error) {
	capsJSON, err := marshalInstallationCapsWithCredentialState(item.Capabilities, tool, accID, instAccounts)
	if err != nil {
		return domain.Installation{}, err
	}
	compat := strings.TrimSpace(item.CompatStatus)
	if compat == "" || !isValidCompatStatus(compat) {
		compat = domain.EvaluateCompatStatus(item.Version, item.TestedMinVersion, item.TestedMaxVersion)
	}
	saved, err := s.stores.Installations.UpsertInstallation(txCtx, domain.Installation{
		MachineID:        actor.MachineID,
		MachineName:      actor.MachineName,
		Tool:             tool,
		Version:          strings.TrimSpace(item.Version),
		ToolAccountID:    accID,
		Capabilities:     capsJSON,
		MeasuredAt:       &now,
		TestedMinVersion: strings.TrimSpace(item.TestedMinVersion),
		TestedMaxVersion: strings.TrimSpace(item.TestedMaxVersion),
		CompatStatus:     compat,
	})
	if err != nil {
		return domain.Installation{}, err
	}
	return s.attachInstallationAccountsInTx(txCtx, saved, item, accID, instAccounts, now)
}

func (s *Service) attachInstallationAccountsInTx(txCtx context.Context, saved domain.Installation, item InstallationItemInput, accID *int64, instAccounts []domain.InstallationAccount, now time.Time) (domain.Installation, error) {
	if len(instAccounts) > 0 {
		for i := range instAccounts {
			instAccounts[i].InstallationID = saved.ID
		}
		if err := s.stores.InstallAccounts.SyncInstallationAccounts(txCtx, saved.ID, instAccounts); err != nil {
			return domain.Installation{}, err
		}
		saved.Accounts = instAccounts
		return saved, nil
	}
	if accID == nil {
		if err := s.stores.InstallAccounts.SyncInstallationAccounts(txCtx, saved.ID, nil); err != nil {
			return domain.Installation{}, err
		}
		saved.Accounts = nil
		return saved, nil
	}
	legacyModels := declaredModelList(item.Capabilities)
	ia := domain.InstallationAccount{
		InstallationID: saved.ID,
		ToolAccountID:  *accID,
		Models:         legacyModels,
		MeasuredAt:     &now,
	}
	if err := s.stores.InstallAccounts.UpsertInstallationAccount(txCtx, ia); err != nil {
		return domain.Installation{}, err
	}
	saved.Accounts = []domain.InstallationAccount{ia}
	return saved, nil
}

// UpsertConnectorQuotas persists measured quota windows and appends history rows.
func (s *Service) UpsertConnectorQuotas(ctx context.Context, actor domain.Actor, items []QuotaItemInput) ([]domain.QuotaWindow, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return nil, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may report quotas.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	now := s.clock.Now().UTC()
	existingQuotas, _ := s.stores.Quotas.ListQuotasByOwner(ctx, actor.UserID)
	out := make([]domain.QuotaWindow, 0, len(items))
	lifted := false

	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		for _, item := range items {
			prov := strings.ToLower(strings.TrimSpace(item.Provider))
			win := domain.ConnectorQuotaWindow(item.WindowName)
			if prov == "" || win == "" {
				return domain.InvalidInput(
					apiv3.CodeInvalidField,
					"Each quota entry requires provider and window_name.",
					"Specify 'provider' and 'window_name' (e.g. '5h' or 'week').",
					apiv3.FieldProblem{Name: "quotas", Problem: "provider and window_name are required"},
				)
			}
			key := strings.TrimSpace(item.AccountKey)
			if key == "" {
				key = prov + ":default"
			}
			label := strings.TrimSpace(item.AccountLabel)
			if label == "" {
				label = prov
			}
			acc, err := s.stores.ToolAccounts.UpsertToolAccount(txCtx, domain.ToolAccount{
				OwnerUserID: actor.UserID,
				Provider:    prov,
				Label:       label,
				Type:        "subscription",
				Key:         key,
			})
			if err != nil {
				return err
			}
			measuredAt := now
			if item.MeasuredAt != nil && !item.MeasuredAt.IsZero() {
				measuredAt = item.MeasuredAt.UTC()
			}
			if item.Utilization != nil {
				_, done, err := s.liftSharedRefusals(txCtx, actor, acc, measuredAt, now)
				if err != nil {
					return err
				}
				lifted = lifted || done
			}
			saved, err := s.stores.Quotas.UpsertQuota(txCtx, actor.UserID, domain.QuotaWindow{
				ToolAccountID: acc.ID,
				Scope:         strings.ToLower(strings.TrimSpace(item.Scope)),
				WindowName:    win,
				Utilization:   item.Utilization,
				ResetsAt:      item.ResetsAt,
				MeasuredAt:    measuredAt,
				Source:        item.Source,
				Reliability:   item.Reliability,
				Machine:       actor.MachineName,
			})
			if err != nil {
				return err
			}
			out = append(out, saved)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if lifted {
		s.wakeCreditResumed(ctx, actor.UserID, now)
	} else {
		s.maybeWakeCreditResumed(ctx, actor.UserID, existingQuotas, out, now)
	}
	return out, nil
}

// ReportOutOfCredit handles POST /api/v3/connector/out-of-credit (with optional
// session_id), records an observed 100% quota reading, and evaluates whether
// automatic quota failover is enabled (off by default) and eligible.
func (s *Service) ReportOutOfCredit(ctx context.Context, actor domain.Actor, in OutOfCreditInput) (OutOfCreditResult, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return OutOfCreditResult{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may report out-of-credit events.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	in.Window = domain.ConnectorQuotaWindow(in.Window)
	now := s.clock.Now().UTC()
	rec, err := s.recordOutOfCredit(ctx, actor, in, now, nil)
	if err != nil {
		return OutOfCreditResult{}, s.deferReport(actor, in, now, err)
	}
	// Sent again and recorded: the copy waiting for a retry is done with.
	s.deferred.remove(reportKey(actor, in))

	autoSwitch, err := s.stores.Quotas.GetUserAutoSwitchOnUnavailable(ctx, actor.UserID)
	if err != nil {
		return OutOfCreditResult{}, err
	}

	eligible := s.outOfCreditSessionEligible(ctx, in)

	return OutOfCreditResult{
		Recorded:          true,
		Provider:          rec.provider,
		Scope:             rec.scope,
		Window:            rec.window,
		SessionID:         in.SessionID,
		AutoSwitchEnabled: autoSwitch,
		FailoverEligible:  autoSwitch && eligible,
	}, nil
}

// outOfCreditProvider is the provider the report names, else the one its tool
// draws on; "" when the report names neither.
func (s *Service) outOfCreditProvider(ctx context.Context, actor domain.Actor, in OutOfCreditInput) (string, error) {
	prov := strings.ToLower(strings.TrimSpace(in.Provider))
	if prov != "" || strings.TrimSpace(in.Tool) == "" {
		return prov, nil
	}
	prov = domain.ProviderOfTool(in.Tool)
	// A tool served by another provider's account reports against that
	// account: the machine's installations of the tool say which, when
	// they all draw on the same provider.
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, actor.MachineID)
	if err != nil {
		return "", err
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, actor.UserID)
	if err != nil {
		return "", err
	}
	if p := domain.ToolInstallationsProvider(in.Tool, insts, accounts); p != "" {
		prov = p
	}
	return prov, nil
}

type recordedOutOfCredit struct{ provider, scope, window string }

// reportGuard says, inside the transaction, whether a late report still holds
// on one of the accounts it may concern; shared when there are several.
type reportGuard func(txCtx context.Context, acc domain.ToolAccount, shared bool, scope, window string) (bool, error)

// recordOutOfCredit writes the report received at receivedAt on the account it
// concerns, or on each account it may concern when nothing says which; holds is nil
// when the report has just arrived.
func (s *Service) recordOutOfCredit(ctx context.Context, actor domain.Actor, in OutOfCreditInput, receivedAt time.Time, holds reportGuard) (recordedOutOfCredit, error) {
	var rec recordedOutOfCredit
	prov, err := s.outOfCreditProvider(ctx, actor, in)
	if err != nil {
		return rec, err
	}
	if prov == "" {
		return rec, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Provider or tool is required to report an out-of-credit event.",
			"Provide 'provider' or 'tool' in the request body.",
			apiv3.FieldProblem{Name: "provider", Problem: "required"},
		)
	}
	win := in.Window
	if win == "" {
		win = "5h"
	}
	rec = recordedOutOfCredit{provider: prov, scope: strings.ToLower(strings.TrimSpace(in.Scope)), window: win}
	resetsAt := domain.OutOfCreditResetsAt(in.ResetsAt, receivedAt)
	wall := domain.WallThreshold
	// Only a reset time the tool gave counts as one: the default is Odea's own.
	stated := domain.StatedReset(in.ResetsAt, receivedAt)
	reliability := domain.QuotaReliabilityObserved
	if stated != nil {
		reliability = domain.QuotaReliabilityOfficial
	}
	return rec, s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		concerned, err := s.outOfCreditAccounts(txCtx, actor, prov, in)
		if err != nil {
			return err
		}
		for _, acc := range concerned.accounts {
			if holds != nil {
				if ok, err := holds(txCtx, acc, concerned.shared, rec.scope, rec.window); err != nil {
					return err
				} else if !ok {
					continue
				}
			}
			if err := s.recordRefusalOnAccount(txCtx, actor, acc, concerned.shared, domain.QuotaWindow{
				ToolAccountID: acc.ID,
				Scope:         rec.scope,
				WindowName:    rec.window,
				Utilization:   &wall,
				ResetsAt:      &resetsAt,
				MeasuredAt:    receivedAt,
				Source:        domain.QuotaSourceOutOfCredit,
				Reliability:   reliability,
				Machine:       actor.MachineName,
				Unattributed:  concerned.shared,
			}, in.Detail, stated); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) outOfCreditSessionEligible(ctx context.Context, in OutOfCreditInput) bool {
	if in.SessionID == nil || *in.SessionID <= 0 {
		return false
	}
	sess, err := s.sessions.GetSessionByID(ctx, *in.SessionID)
	return err == nil && sess.EndedAt == nil
}
