package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const (
	DecisionDelegationMaxDuration = 30 * 24 * time.Hour
	maxDecidedByRunes             = 100
)

type DecisionDelegation struct {
	ID          int64
	OwnerUserID int64
	AgentID     int64
	Kind        DecisionDelegationKind
	MachineIDs  []int64
	ExpiresAt   time.Time
	GrantedAt   time.Time
	UpdatedAt   *time.Time
	WithdrawnAt *time.Time
}

func (d DecisionDelegation) Status(now time.Time) DecisionDelegationStatus {
	if d.WithdrawnAt != nil {
		return DecisionDelegationStatusWithdrawn
	}
	if !d.ExpiresAt.After(now) {
		return DecisionDelegationStatusExpired
	}
	return DecisionDelegationStatusActive
}

func (d DecisionDelegation) CoversMachine(machineID int64) bool {
	return machineID > 0 && slices.Contains(d.MachineIDs, machineID)
}

func (d DecisionDelegation) IsActiveAt(now time.Time) bool {
	return d.Status(now) == DecisionDelegationStatusActive
}

func ValidateDecisionDelegationOwner(actor Actor) *Refusal {
	if !actor.IsAuthenticated() {
		return Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required to manage decision delegations.",
			"Sign in on the web interface as the owner.",
		)
	}
	if actor.Kind != ActorOperator || actor.UserID <= 0 {
		return Forbidden(
			apiv3.CodeNotOperator,
			"Only the signed-in owner can grant, change, or withdraw a decision delegation.",
			"Sign in on the web interface; an agent, guest, or gateway can never manage delegations.",
		)
	}
	return nil
}

func ValidateDecisionDelegationGrant(
	rawKind string,
	machineIDs []int64,
	expiresAt time.Time,
	now time.Time,
) (DecisionDelegationKind, []int64, *Refusal) {
	kind, ok := ParseDecisionDelegationKind(rawKind)
	if !ok {
		return "", nil, InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Delegation kind %q is not supported.", strings.TrimSpace(rawKind)),
			"Use accept_free_tool.",
			apiv3.FieldProblem{Name: "kind", Problem: "must be accept_free_tool"},
		)
	}
	deduped, refusal := normalizeDelegationMachineIDs(machineIDs)
	if refusal != nil {
		return "", nil, refusal
	}
	if refusal := ValidateDecisionDelegationExpiry(expiresAt, now); refusal != nil {
		return "", nil, refusal
	}
	return kind, deduped, nil
}

func ValidateDecisionDelegationExpiry(expiresAt time.Time, now time.Time) *Refusal {
	if expiresAt.IsZero() {
		return InvalidInput(
			apiv3.CodeInvalidField,
			"An end date is required for a decision delegation.",
			"Set expires_at to a future timestamp at most 30 days ahead.",
			apiv3.FieldProblem{Name: "expires_at", Problem: "required"},
		)
	}
	utcExp := expiresAt.UTC()
	utcNow := now.UTC()
	if !utcExp.After(utcNow) {
		return InvalidInput(
			apiv3.CodeInvalidField,
			"The delegation end date must be in the future.",
			"Set expires_at to a future timestamp at most 30 days ahead.",
			apiv3.FieldProblem{Name: "expires_at", Problem: "must_be_future"},
		)
	}
	if utcExp.After(utcNow.Add(DecisionDelegationMaxDuration)) {
		return InvalidInput(
			apiv3.CodeInvalidField,
			"A decision delegation cannot last more than 30 days.",
			"Set expires_at within 30 days from now.",
			apiv3.FieldProblem{Name: "expires_at", Problem: "exceeds_30_days"},
		)
	}
	return nil
}

func normalizeDelegationMachineIDs(machineIDs []int64) ([]int64, *Refusal) {
	if len(machineIDs) == 0 {
		return nil, InvalidInput(
			apiv3.CodeInvalidField,
			"At least one machine is required for a decision delegation.",
			"Provide one or more active machine IDs in machine_ids.",
			apiv3.FieldProblem{Name: "machine_ids", Problem: "required"},
		)
	}
	seen := make(map[int64]bool, len(machineIDs))
	out := make([]int64, 0, len(machineIDs))
	for _, machineID := range machineIDs {
		if machineID <= 0 {
			return nil, InvalidInput(
				apiv3.CodeInvalidField,
				"Every machine ID must be a positive integer.",
				"Provide valid active machine IDs in machine_ids.",
				apiv3.FieldProblem{Name: "machine_ids", Problem: "must_be_positive"},
			)
		}
		if seen[machineID] {
			continue
		}
		seen[machineID] = true
		out = append(out, machineID)
	}
	slices.Sort(out)
	return out, nil
}

func ValidateDelegatedToolActor(actor Actor, isLiaison bool) *Refusal {
	if !actor.IsAuthenticated() {
		return Unauthorized(
			apiv3.CodeAccessDenied,
			"Authentication as an agent session is required to accept a tool.",
			"Authenticate with X-Odea-Token and X-Odea-Session.",
		)
	}
	if actor.Kind != ActorSession ||
		actor.SessionID <= 0 ||
		actor.AgentID <= 0 ||
		actor.UserID <= 0 ||
		actor.GatewayID != 0 ||
		IsGatewayAgentType(actor.AgentType) ||
		IsHumanAgentType(actor.AgentType) ||
		isLiaison ||
		strings.TrimSpace(actor.AgentName) == "" ||
		strings.TrimSpace(actor.MachineName) == "" ||
		strings.TrimSpace(actor.SessionCode) == "" {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"Only a personal agent session can use a decision delegation.",
			"Run odea accept-tool from a personal agent session that holds an active delegation.",
		)
	}
	return nil
}

func FormatDelegatedDecider(actor Actor) string {
	handle := strings.TrimSpace(actor.AgentName) + "@" + strings.TrimSpace(actor.MachineName)
	code := strings.TrimSpace(actor.SessionCode)
	if code == "" {
		return TruncateRunes(handle, maxDecidedByRunes)
	}
	suffix := "#" + code
	suffixLen := len([]rune(suffix))
	if suffixLen >= maxDecidedByRunes {
		return TruncateRunes(suffix, maxDecidedByRunes)
	}
	return TruncateRunes(handle, maxDecidedByRunes-suffixLen) + suffix
}

func EffectiveDelegatedAccountTier(account DelegatedToolAccount) BillingTier {
	if BillsAtZero(ToolAccount{Type: account.Type, AtZero: account.AtZero}) {
		return BillingTierPaid
	}
	rawOverride := strings.TrimSpace(string(account.BillingTierOverride))
	if rawOverride != "" && !IsValidBillingTierOverride(rawOverride) {
		return BillingTierPaid
	}
	if strings.EqualFold(strings.TrimSpace(account.Type), AccountTypeLocal) {
		return BillingTierLocal
	}
	if len(account.Allowances) > 0 {
		for _, allowance := range account.Allowances {
			if allowance.Payer != AllowancePayerFree {
				return BillingTierPaid
			}
		}
		if rawOverride != "" {
			return EffectiveBillingTier(BillingTierFree, account.BillingTierOverride)
		}
		return BillingTierFree
	}
	parsedTier, known := ParseBillingTier(string(account.BillingTier))
	if !known {
		parsedTier = BillingTierPaid
	}
	if rawOverride != "" {
		return EffectiveBillingTier(parsedTier, account.BillingTierOverride)
	}
	return parsedTier
}

func CheckDelegatedFreeToolAcceptance(input DelegatedToolAcceptanceInput) (DecisionDelegation, *Refusal) {
	if refusal := ValidateDelegatedToolActor(input.Actor, input.IsLiaison); refusal != nil {
		return DecisionDelegation{}, refusal
	}
	toolName := strings.TrimSpace(input.Tool)
	if toolName == "" {
		return DecisionDelegation{}, InvalidInput(
			apiv3.CodeInvalidField,
			"Tool name is required.",
			"Provide the detected tool name.",
			apiv3.FieldProblem{Name: "tool", Problem: "required"},
		)
	}
	if input.MachineID <= 0 || input.MachineOwnerUserID <= 0 || input.MachineOwnerUserID != input.Actor.UserID {
		return DecisionDelegation{}, NotFound(
			apiv3.CodeNoMachine,
			fmt.Sprintf("Machine %q was not found.", strings.TrimSpace(input.MachineName)),
			"Provide the name of an active machine owned by your owner.",
		)
	}
	if input.MachineRetired {
		return DecisionDelegation{}, Conflict(
			apiv3.CodeMachineRetired,
			fmt.Sprintf("Machine %q has been retired.", input.MachineName),
			"Choose an active machine.",
		)
	}
	delegation, refusal := matchActiveDelegation(input.Delegations, input.Actor.UserID, input.Actor.AgentID, input.MachineID, input.MachineName, input.Now)
	if refusal != nil {
		return DecisionDelegation{}, refusal
	}
	if refusal := checkDelegatedToolState(input.ToolInstalled, input.ToolState, toolName, input.MachineName); refusal != nil {
		return DecisionDelegation{}, refusal
	}
	if refusal := checkDelegatedToolAccounts(input.Accounts, toolName, input.MachineName); refusal != nil {
		return DecisionDelegation{}, refusal
	}
	return delegation, nil
}

func matchActiveDelegation(
	delegations []DecisionDelegation,
	ownerUserID, agentID, machineID int64,
	machineName string,
	now time.Time,
) (DecisionDelegation, *Refusal) {
	var sawWithdrawn, sawExpired bool
	for _, delegation := range delegations {
		if delegation.OwnerUserID != ownerUserID ||
			delegation.AgentID != agentID ||
			delegation.Kind != DecisionDelegationAcceptFreeTool ||
			!delegation.CoversMachine(machineID) {
			continue
		}
		switch delegation.Status(now) {
		case DecisionDelegationStatusActive:
			return delegation, nil
		case DecisionDelegationStatusWithdrawn:
			sawWithdrawn = true
		case DecisionDelegationStatusExpired:
			sawExpired = true
		}
	}
	if sawWithdrawn {
		return DecisionDelegation{}, Forbidden(
			apiv3.CodeDelegationWithdrawn,
			fmt.Sprintf("Your accept_free_tool delegation for machine %q was withdrawn.", machineName),
			"Ask the owner to grant a new delegation or accept the tool on the Machines screen.",
		)
	}
	if sawExpired {
		return DecisionDelegation{}, Forbidden(
			apiv3.CodeDelegationExpired,
			fmt.Sprintf("Your accept_free_tool delegation for machine %q has expired.", machineName),
			"Ask the owner to renew the delegation or accept the tool on the Machines screen.",
		)
	}
	return DecisionDelegation{}, Forbidden(
		apiv3.CodeDelegationRequired,
		fmt.Sprintf("No active accept_free_tool delegation covers machine %q for this agent.", machineName),
		"Ask the owner to grant an accept_free_tool delegation for this agent and machine on the Machines screen.",
	)
}

func checkDelegatedToolState(installed bool, rawState, toolName, machineName string) *Refusal {
	state := strings.ToLower(strings.TrimSpace(rawState))
	switch state {
	case "excluded":
		return Conflict(
			apiv3.CodeToolExcluded,
			fmt.Sprintf("Tool %q was excluded by the owner on machine %q and stays excluded.", toolName, machineName),
			"Ask the owner to reconsider this tool on the Machines screen.",
		)
	case "removed":
		return Conflict(
			apiv3.CodeToolRemoved,
			fmt.Sprintf("Tool %q was removed by the owner on machine %q and stays removed.", toolName, machineName),
			"Ask the owner to reconsider this tool on the Machines screen.",
		)
	case "confirmed":
		return Conflict(
			apiv3.CodeAlreadyDecided,
			fmt.Sprintf("Tool %q is already confirmed on machine %q.", toolName, machineName),
			"No action is needed; the tool is already accepted.",
		)
	}
	if !installed || state != "detected" {
		return Conflict(
			apiv3.CodeToolNotDetected,
			fmt.Sprintf("Tool %q is not in detected state on machine %q.", toolName, machineName),
			"Wait for the machine to detect the tool, or check odea machines.",
		)
	}
	return nil
}

func checkDelegatedToolAccounts(accounts []DelegatedToolAccount, toolName, machineName string) *Refusal {
	if len(accounts) == 0 {
		return Conflict(
			apiv3.CodeToolAccountRequired,
			fmt.Sprintf("Machine %q declares no account for tool %q; accepting a tool without declared accounts is refused.", machineName, toolName),
			"Wait for the machine to declare a free or local account for this tool, or ask the owner to accept it on the Machines screen.",
		)
	}
	for _, account := range accounts {
		tier := EffectiveDelegatedAccountTier(account)
		if tier != BillingTierFree && tier != BillingTierLocal {
			accountLabel := strings.TrimSpace(account.Label)
			if accountLabel == "" {
				accountLabel = strings.TrimSpace(account.Provider)
			}
			return Conflict(
				apiv3.CodeToolNotFree,
				fmt.Sprintf("Tool %q on machine %q has a non-free account (%s), so accept_free_tool refuses it.", toolName, machineName, accountLabel),
				"Ask the owner to accept paid or unknown-tier tools on the Machines screen.",
			)
		}
	}
	return nil
}
