package toolaccounts

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) resolveInstallationAccountsInTx(txCtx context.Context, actor domain.Actor, item InstallationItemInput, tool string, now time.Time) (*int64, []domain.InstallationAccount, error) {
	if len(item.Accounts) > 0 && actor.UserID > 0 {
		return s.resolveInstallationMultiAccountsInTx(txCtx, actor, item, tool, now)
	}
	accID, err := s.resolveInstallationLegacyAccountInTx(txCtx, actor, item, tool)
	return accID, nil, err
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
	if p := parallelAccountsBoolOfItem(item); p != nil {
		if *p {
			return domain.ParallelAccountsYes
		}
		return domain.ParallelAccountsNo
	}
	return domain.ParallelAccountsUnknown
}

func parallelAccountsBoolOfItem(item InstallationItemInput) *bool {
	if item.ParallelAccounts != nil {
		v := *item.ParallelAccounts
		return &v
	}
	if raw, ok := item.Capabilities["parallel_accounts"]; ok {
		var b bool
		if json.Unmarshal(raw, &b) == nil {
			return &b
		}
	}
	return nil
}

func launchConsentOfItem(item InstallationItemInput) *apiv3.LaunchConsent {
	if clean := item.LaunchConsent.Normalized(); clean != nil {
		return clean
	}
	if raw, ok := item.Capabilities["launch_consent"]; ok {
		var parsed apiv3.LaunchConsent
		if json.Unmarshal(raw, &parsed) == nil {
			return parsed.Normalized()
		}
	}
	return nil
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
		if acc.ID == 0 || acc.EndedAt != nil {
			continue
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
	if acc.EndedAt != nil {
		return nil, nil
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
		if k == "credential_missing" || k == "launch_consent" {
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
	available, checkedAt := domain.ReadAvailableVersion(item.AvailableVersion, item.AvailableCheckedAt)
	saved, err := s.stores.Installations.UpsertInstallation(txCtx, domain.Installation{
		MachineID:        actor.MachineID,
		MachineName:      actor.MachineName,
		Tool:             tool,
		Version:          strings.TrimSpace(item.Version),
		Capabilities:     capsJSON,
		LaunchConsent:    launchConsentOfItem(item),
		ParallelAccounts: parallelAccountsBoolOfItem(item),
		MeasuredAt:       &now,
		TestedMinVersion: strings.TrimSpace(item.TestedMinVersion),
		TestedMaxVersion: strings.TrimSpace(item.TestedMaxVersion),
		CompatStatus:     compat,
		VersionMajor:     strings.TrimSpace(item.VersionMajor),
		UntestedMajor:    item.UntestedMajor && strings.TrimSpace(item.VersionMajor) != "",

		AvailableVersion:   available,
		AvailableCheckedAt: checkedAt,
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
			instAccounts[i].IsDefault = i == 0
		}
		if err := s.stores.InstallAccounts.SyncInstallationAccounts(txCtx, saved.ID, instAccounts); err != nil {
			return domain.Installation{}, err
		}
		defID := instAccounts[0].ToolAccountID
		saved.ToolAccountID = &defID
		saved.Accounts = instAccounts
		return saved, nil
	}
	if accID == nil {
		if err := s.stores.InstallAccounts.SyncInstallationAccounts(txCtx, saved.ID, nil); err != nil {
			return domain.Installation{}, err
		}
		saved.ToolAccountID = nil
		saved.Accounts = nil
		return saved, nil
	}
	legacyModels := declaredModelList(item.Capabilities)
	ia := domain.InstallationAccount{
		InstallationID: saved.ID,
		ToolAccountID:  *accID,
		IsDefault:      true,
		Models:         legacyModels,
		MeasuredAt:     &now,
	}
	if err := s.stores.InstallAccounts.UpsertInstallationAccount(txCtx, ia); err != nil {
		return domain.Installation{}, err
	}
	saved.ToolAccountID = accID
	saved.Accounts = []domain.InstallationAccount{ia}
	return saved, nil
}

func (s *Service) UpsertConnectorQuotas(ctx context.Context, actor domain.Actor, items []QuotaItemInput) ([]domain.QuotaWindow, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return nil, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may report quotas.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	now := s.clock.Now().UTC()
	existingQuotas, err := s.stores.Quotas.ListQuotasByOwner(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.QuotaWindow, 0, len(items))
	lifted := false

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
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
			if acc.EndedAt != nil {
				continue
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
