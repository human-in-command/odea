package worker

// Where the credit failover sends a session: the arbiter it asks and the target it
// takes. Which accounts may take the session is domain.CreditTargets.

import (
	"context"
	"fmt"
	"strings"
	"time"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

// creditFailoverArbiterContext holds what the choice of a target reads once for all
// the sessions of one evaluation.
type creditFailoverArbiterContext struct {
	lastLaunch          map[string]time.Time
	lastSwitchByProv    map[string]time.Time
	targetInstallations []domain.Installation
	activeByAccount     map[int64]int
}

// buildCreditFailoverArbiter reads the launches, open sessions and switches the
// choice of a target depends on.
func (s *Service) buildCreditFailoverArbiter(ctx context.Context, ownerID int64, inputs *creditFailoverInputs, now time.Time) (creditFailoverArbiterContext, error) {
	// A suspended account is never a failover target.
	// Nor is one whose tool waits for the consent of the machine's owner.
	out := creditFailoverArbiterContext{
		targetInstallations: domain.WithoutInstallationsAwaitingConsent(
			domain.WithoutSuspendedInstallations(inputs.installations, inputs.accounts)),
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
func creditArbiter(arbiterCtx creditFailoverArbiterContext, inputs *creditFailoverInputs, accounts []domain.ToolAccount, now time.Time) domain.Arbiter {
	arbiter := domain.NewDefaultArbiter()
	for _, acc := range accounts {
		if acc.ManualOnly {
			arbiter.ManualOnly[acc.Provider] = true
		}
	}
	arbiter.Suspended = domain.SuspendedProviders(accounts)
	arbiter.Unknown = domain.UnknownFillings(accounts, inputs.quotas, now)
	arbiter.Weights = domain.LaunchWeights(accounts)
	arbiter.PreferredTools = domain.PreferredToolsOf(accounts)
	arbiter.LastLaunch = arbiterCtx.lastLaunch
	arbiter.AccountTiers = domain.BillingTiersOf(accounts)
	arbiter.QuotaPaused = domain.QuotaPausedProviders(accounts, now)
	arbiter.LocalUnavailable = domain.LocalUnavailableOf(inputs.installations, accounts, arbiterCtx.activeByAccount)
	return arbiter
}

// creditSwitchTarget is where a session goes: the installation, the model, and the
// accounts its launch may resolve to.
type creditSwitchTarget struct {
	installation *domain.Installation
	model        domain.AvailableModel
	accounts     []domain.ToolAccount
}

// selectCreditFailoverTarget finds the best failover target for a blocked
// session when its switch history allows a switch; nil when there is none.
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
	// Find the best target of the same level on the same machine, respecting project marks.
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
	targets := domain.NewCreditTargets(inputs.accounts, installationsOfMachine(arbiterCtx.targetInstallations, c.sess.MachineID), c.account, c.tried, inputs.board, now)
	targets.Installations = domain.FilterInstallationsForTried(
		domain.InstallationsForProject(targets.Installations, targets.Accounts, c.project), c.tried)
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
	inst, model := pickFailoverTarget(
		creditArbiter(arbiterCtx, inputs, targets.Accounts, now).ForProject(c.project, targets.Accounts), catalog,
		domain.QuotasByProvider(targets.Accounts, inputs.quotas), arbiterCtx.lastSwitchByProv, targets,
		c.tool, rank, c.cause, now,
	)
	// No successor in a project the owner has not approved.
	if inst == nil || (choicesRead &&
		domain.RepositoryToApprove(inst.Tool, knownOnMachine, c.sess.Repo, c.sess.CWD, machChoices) != nil) {
		return nil, nil
	}
	return &creditSwitchTarget{installation: inst, model: model, accounts: targets.AccountsFor(*inst, model.Account)}, nil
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
		if orchestrationapp.IsSyntheticInstallation(inst) || orchestrationapp.IsInstallationNotSpawnable(inst, nil) {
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
		if strings.EqualFold(m.Tool, currentTool) && (!installationRunsParallel(inst) || strings.TrimSpace(m.Account) == "") {
			continue
		}
		available = append(available, m)
	}

	quotaAccounts := make(map[string]domain.QuotaAccount, len(quotasByProv))
	for prov, windows := range quotasByProv {
		quotaAccounts[prov] = orchestrationapp.BuildQuotaAccount(prov, windows, now)
	}
	choice := arbiter.ChooseCreditSwitchTarget(available, quotaAccounts, quotasByProv, lastSwitchByProv, rank, cause, now)
	if choice == nil {
		return nil, domain.AvailableModel{}
	}
	return instByTool[choice.Model.Tool], choice.Model
}

// installationRunsParallel reports whether the installation runs several accounts
// at once (see domain.ParallelAccountsOfInstallation).
func installationRunsParallel(inst *domain.Installation) bool {
	return domain.ParallelAccountsOfInstallation(*inst) == domain.ParallelAccountsYes
}
