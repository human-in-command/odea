package worker

import (
	"context"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
)

type creditFailoverArbiterContext struct {
	lastLaunch          map[string]time.Time
	lastSwitchByProv    map[string]time.Time
	targetInstallations []domain.Installation
	activeByAccount     map[int64]int
}

func (s *Service) buildCreditFailoverArbiter(ctx context.Context, ownerID int64, inputs *creditFailoverInputs, now time.Time) (creditFailoverArbiterContext, error) {
	// A suspended account is never a failover target.
	// Nor is one whose tool waits for the consent of the machine's owner.
	out := creditFailoverArbiterContext{
		targetInstallations: domain.WithoutInstallationsAwaitingMajorConfirmation(domain.WithoutInstallationsAwaitingConsent(
			domain.WithoutSuspendedInstallations(inputs.installations, inputs.accounts))),
	}
	if s.stores.CreditArbitration == nil {
		return out, nil
	}
	// free subscriptions without a reading take turns (#970)
	launches, err := s.stores.CreditArbitration.ListProviderLastLaunches(ctx, ownerID)
	if err != nil {
		return creditFailoverArbiterContext{}, fmt.Errorf("list last launches: %w", err)
	}
	out.lastLaunch = domain.LastLaunchByProvider(launches)
	for _, acc := range inputs.accounts {
		if domain.EffectiveAccountBillingTier(acc) != domain.BillingTierLocal {
			continue
		}
		openSessions, err := s.stores.CreditArbitration.ListOpenSessionsForArbitration(ctx, ownerID)
		if err != nil {
			return creditFailoverArbiterContext{}, fmt.Errorf("list open sessions: %w", err)
		}
		out.activeByAccount = domain.CountActiveSessionsByAccount(openSessions)
		break
	}
	recentSwitches, err := s.stores.CreditArbitration.ListRecentCreditSwitches(ctx, ownerID, now.Add(-domain.CreditTargetCooldown))
	if err != nil {
		return creditFailoverArbiterContext{}, fmt.Errorf("list recent credit switches: %w", err)
	}
	out.lastSwitchByProv = domain.LatestCreditSwitchByProvider(recentSwitches, now)
	return out, nil
}

// creditArbiter is the arbiter over the accounts that may take a session: the tier,
// the marks and the pauses it reads are theirs, never those of the account left.
func creditArbiter(arbiterCtx creditFailoverArbiterContext, inputs *creditFailoverInputs, targets domain.CreditTargets, quotas []domain.QuotaWindow, now time.Time) domain.Arbiter {
	accounts := targets.Accounts
	arbiter := domain.NewDefaultArbiter()
	arbiter.ManualOnly = domain.ManualOnlyAccounts(accounts)
	arbiter.Suspended = domain.SuspendedAccounts(accounts)
	arbiter.UnusableKey = domain.UnusableKeyAccounts(accounts)
	arbiter.Unknown = domain.UnknownFillings(domain.AccountsOn(targets.Installations, accounts), quotas, now)
	arbiter.PreferredTools = domain.PreferredToolsOf(accounts)
	arbiter.LastLaunch = arbiterCtx.lastLaunch
	arbiter.AccountTiers = domain.BillingTiersOf(accounts)
	arbiter.ReadKeyFacts(accounts, quotas)
	arbiter.QuotaPaused = domain.QuotaPausedProviders(accounts, now)
	arbiter.Unreadable = domain.UnreadableRemainders(accounts)
	arbiter.LocalUnavailable = domain.LocalUnavailableOf(inputs.installations, accounts, arbiterCtx.activeByAccount)
	return arbiter
}

type creditSwitchTarget struct {
	installation *domain.Installation
	model        domain.AvailableModel
	accounts     []domain.ToolAccount
	quotas       []domain.QuotaWindow
	level        string
}

func (s *Service) selectCreditFailoverTarget(ctx context.Context, c creditBlockedSession, inputs *creditFailoverInputs, arbiterCtx creditFailoverArbiterContext, switchHistory domain.CreditSwitchHistory, now time.Time) (*creditSwitchTarget, error) {
	// Suspending is the human's own act: it always switches, regardless of
	// auto_switch_on_unavailable. Exhausted credit and repeated launch
	// failures require the setting.
	if (!inputs.autoSwitch && c.cause != domain.UnavailableCauseSuspended) || !domain.CreditSwitchAllowed(switchHistory, now) {
		return nil, nil
	}
	// The machine's known installations, before suspension filtering: when
	// every one of them is suspended there is no candidate, and resolving
	// from the filtered ones alone would offer the whole grid (#732).
	knownOnMachine := installationsOfMachine(inputs.installations, c.sess.MachineID)
	var (
		machChoices []domain.InventoryChoice
		choicesRead bool
	)
	if s.stores.CreditArbitration != nil {
		// The repository approval check below depends on them.
		choices, err := s.stores.CreditArbitration.ListInventoryChoicesByMachine(ctx, c.sess.MachineID)
		if err != nil {
			return nil, fmt.Errorf("list inventory choices: %w", err)
		}
		machChoices, choicesRead = choices, true
	}
	rank := domain.SuccessorRank(0, creditSwitchLevel(c), c.tool, c.sess.Model, c.sess.Reasoning, inputs.choices, inputs.overrides)
	var sourceScopes []string
	if m := strings.TrimSpace(c.sess.Model); m != "" && !domain.IsToolOwnPick(m) {
		sourceScopes = domain.ScopesForModel(c.tool, m, c.provider)
	}
	targets := domain.NewCreditTargets(inputs.accounts, installationsOfMachine(arbiterCtx.targetInstallations, c.sess.MachineID), c.account, sourceScopes, c.cause, c.tried, inputs.board, now)
	targets.Installations = domain.FilterInstallationsForTried(
		domain.InstallationsForProject(targets.Installations, targets.Accounts, c.project), c.tried)
	if choicesRead {
		targets.Installations = domain.FilterInstallationsForProjectApproval(targets.Installations, knownOnMachine, c.sess.Repo, c.sess.CWD, machChoices)
	}
	// As for a launch, a model of the grid takes the exact ID its tool declares:
	// the host connector refuses any other.
	catalog := domain.FilterModelsForTried(
		shared.ResolveArbitrableModelsForAccounts(targets.Installations, targets.Accounts, inputs.choices, inputs.overrides), targets.Accounts, targets.Installations, c.tried)
	if domain.AllKnownInstallationsSuspended(knownOnMachine, inputs.accounts) {
		catalog = nil
	}
	if c.project.ClientZDR || c.project.NoSupervised {
		catalog = domain.ModelsOffered(catalog, targets.Installations, targets.Accounts, c.project, c.project.ClientZDR)
	}
	quotas := s.stores.KeyCredit.With(ctx, inputs.ownerID, targets.Accounts, inputs.quotas, now)
	levels := s.seatBounds(ctx, c.sess)
	catalog = levels.Models(catalog)
	inst, model, level := pickWithinSeat(levels, rank, c.sess.Reasoning, inputs, func(asked int) (*domain.Installation, domain.AvailableModel) {
		return pickFailoverTarget(
			creditArbiter(arbiterCtx, inputs, targets, quotas, now).ForProject(c.project, targets.Accounts), catalog,
			domain.QuotasBySubscription(targets.Accounts, quotas), arbiterCtx.lastSwitchByProv, targets,
			c.tool, asked, c.cause, now,
		)
	})
	// No successor in a project the owner has not approved.
	if inst == nil || (choicesRead &&
		domain.RepositoryToApprove(inst.Tool, knownOnMachine, c.sess.Repo, c.sess.CWD, machChoices) != nil) {
		return nil, nil
	}
	return &creditSwitchTarget{installation: inst, model: model, accounts: targets.AccountsForModel(*inst, model), quotas: quotas, level: level}, nil
}

func installationsOfMachine(insts []domain.Installation, machineID int64) []domain.Installation {
	var out []domain.Installation
	for _, inst := range insts {
		if inst.MachineID == machineID {
			out = append(out, inst)
		}
	}
	return out
}

func pickFailoverTarget(
	arbiter domain.Arbiter,
	catalog []domain.AvailableModel,
	quotasByProv map[string][]domain.QuotaWindow,
	lastSwitchByProv map[string]time.Time,
	targets domain.CreditTargets,
	currentTool string,
	rank int,
	cause domain.UnavailableCause,
	now time.Time,
) (*domain.Installation, domain.AvailableModel) {
	instByTool := make(map[string]*domain.Installation)
	for i := range targets.Installations {
		inst := targets.Installations[i]
		if toolaccountsapp.IsSyntheticInstallation(inst) || toolaccountsapp.IsInstallationNotSpawnable(inst, nil) {
			continue
		}
		instByTool[inst.Tool] = &targets.Installations[i]
	}

	var available []domain.AvailableModel
	for _, m := range catalog {
		inst := instByTool[m.Tool]
		if inst == nil || !targets.Serves(*inst, m) {
			continue
		}
		if strings.EqualFold(m.Tool, currentTool) && strings.TrimSpace(m.Account) == "" {
			continue
		}
		available = append(available, m)
	}

	quotaAccounts := make(map[string]domain.QuotaAccount, len(quotasByProv)+len(targets.Accounts))
	provByKey := make(map[string]string, len(targets.Accounts))
	for _, acc := range targets.Accounts {
		key := domain.SubscriptionKey(acc.ID, acc.Provider)
		provByKey[key] = acc.Provider
		quotaAccounts[key] = toolaccountsapp.BuildQuotaAccount(acc.Provider, quotasByProv[key], now)
	}
	for key, windows := range quotasByProv {
		if _, exists := quotaAccounts[key]; exists {
			continue
		}
		prov := provByKey[key]
		if prov == "" {
			prov = key
		}
		quotaAccounts[key] = toolaccountsapp.BuildQuotaAccount(prov, windows, now)
	}
	choice := arbiter.ChooseCreditSwitchTarget(available, quotaAccounts, quotasByProv, lastSwitchByProv, rank, cause, now)
	if choice == nil {
		return nil, domain.AvailableModel{}
	}
	return instByTool[choice.Model.Tool], choice.Model
}
