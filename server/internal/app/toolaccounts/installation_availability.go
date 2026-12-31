package toolaccounts

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"odea/server/internal/domain"
)

func IsSpawnActionType(actionType string) bool {
	return actionType == domain.ActionTypeSessionSpawn
}

func IsSyntheticInstallation(inst domain.Installation) bool {
	return domain.ReadCapabilities(inst.Capabilities).Synthetic
}

func choiceStateExcludes(state string) bool {
	return state == "excluded" || state == "detected" || state == "removed" || state == "absent"
}

func capabilityStateExcludes(rawCaps []byte) bool {
	state := domain.ReadCapabilities(rawCaps).State
	return choiceStateExcludes(NormalizeChoiceState(string(state)))
}

func IsInstallationNotSpawnable(inst domain.Installation, decisions domain.ToolDecisions) bool {
	if domain.InstallationMissingCredential(inst) || domain.InstallationAwaitsConsent(inst) {
		return true
	}
	if st := decisions.StateOf(inst.Tool); st != "" {
		return choiceStateExcludes(st)
	}
	return capabilityStateExcludes(inst.Capabilities)
}

// ConsentBlockedInstallation returns the installation of `tool` (any installed
// one when tool is empty) that only the missing consent keeps from launching:
// the owner's decision does not keep it out.
func ConsentBlockedInstallation(tool string, declared []domain.Installation, choices []domain.InventoryChoice) *domain.Installation {
	var waiting []domain.Installation
	for _, inst := range declared {
		if domain.InstallationAwaitsConsent(inst) && OwnerKeptOutState(inst, choices) == "" {
			waiting = append(waiting, inst)
		}
	}
	if len(waiting) == 0 {
		return nil
	}
	if tool == "" {
		return &waiting[0]
	}
	return MatchInstalledTool(tool, domain.NormalizeToolAlias(tool), waiting)
}

// ownerKeptOutState: the owner's decision that keeps an installed tool out of
// the launchable set — "detected" (not accepted yet) or "excluded" — or "" when
// the tool is launchable by the same rule as IsInstallationNotSpawnable.
func OwnerKeptOutState(inst domain.Installation, choices []domain.InventoryChoice) string {
	if st := domain.ToolDecisionsOf(choices).StateOf(inst.Tool); st != "" {
		if n := NormalizeChoiceState(st); choiceStateExcludes(n) {
			return n
		}
		return ""
	}
	if n := NormalizeChoiceState(string(domain.ReadCapabilities(inst.Capabilities).State)); choiceStateExcludes(n) {
		return n
	}
	return ""
}

func FilterAvailableInstallations(installations []domain.Installation, choices []domain.InventoryChoice) ([]domain.Installation, []domain.Installation, []string) {
	decisions := domain.ToolDecisionsOf(choices)

	declared := make([]domain.Installation, 0, len(installations))
	available := make([]domain.Installation, 0, len(installations))
	seen := make(map[string]struct{}, len(installations))
	names := make([]string, 0, len(installations))
	for _, inst := range installations {
		tool := strings.TrimSpace(inst.Tool)
		if tool == "" || IsSyntheticInstallation(inst) {
			continue
		}
		declared = append(declared, inst)
		if IsInstallationNotSpawnable(inst, decisions) {
			continue
		}
		available = append(available, inst)
		low := strings.ToLower(tool)
		if _, dup := seen[low]; !dup {
			seen[low] = struct{}{}
			names = append(names, tool)
		}
	}
	sort.Strings(names)
	return declared, available, names
}

// SpawnableInstallationsByOwner returns, per active (non-retired) machine owned by
// ownerUserID, the installations that are spawnable according to `FilterAvailableInstallations`
// (excluding synthetic installations, `excluded`/`detected` inventory choices across tool
// aliases, and capability-level `excluded`/`detected` states).
func (s *Service) SpawnableInstallationsByOwner(ctx context.Context, ownerUserID int64) (map[int64][]domain.Installation, error) {
	if s == nil || s.stores.Installations == nil || ownerUserID <= 0 {
		return map[int64][]domain.Installation{}, nil
	}
	all, err := s.stores.Installations.ListInstallationsByOwner(ctx, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list installations by owner %d: %w", ownerUserID, err)
	}
	byMachine := make(map[int64][]domain.Installation)
	for _, inst := range all {
		byMachine[inst.MachineID] = append(byMachine[inst.MachineID], inst)
	}
	machineIDs := make([]int64, 0, len(byMachine))
	for machID := range byMachine {
		machineIDs = append(machineIDs, machID)
	}
	choicesByMachine, err := s.stores.InventoryChoices.ListInventoryChoicesByMachines(ctx, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list inventory choices for machines of owner %d: %w", ownerUserID, err)
	}
	out := make(map[int64][]domain.Installation, len(byMachine))
	for machID, insts := range byMachine {
		_, available, _ := FilterAvailableInstallations(insts, choicesByMachine[machID])
		if len(available) > 0 {
			out[machID] = available
		}
	}
	return out, nil
}

// CanSpawnToolOnMachine reports whether `tool` (matching raw name or canonical alias via
// `domain.NormalizeToolAlias`) matches any spawnable installation in `available`.
func CanSpawnToolOnMachine(tool string, available []domain.Installation) bool {
	raw := strings.TrimSpace(tool)
	if raw == "" || len(available) == 0 {
		return false
	}
	return MatchInstalledTool(raw, domain.NormalizeToolAlias(raw), available) != nil
}

func MatchInstalledTool(rawTool, normalizedTool string, available []domain.Installation) *domain.Installation {
	for i := range available {
		if strings.EqualFold(available[i].Tool, rawTool) {
			return &available[i]
		}
	}
	if normalizedTool != "" && !strings.EqualFold(normalizedTool, rawTool) {
		for i := range available {
			if strings.EqualFold(available[i].Tool, normalizedTool) {
				return &available[i]
			}
		}
	}
	for i := range available {
		if strings.EqualFold(domain.NormalizeToolAlias(available[i].Tool), normalizedTool) {
			return &available[i]
		}
	}
	return nil
}

// MissingSubscriptionInstallation returns the declared installation of the tool
// that has no subscription connected (credential missing), or nil. It names the
// cause of a "not served" refusal when the tool is only kept out by that gap.
func MissingSubscriptionInstallation(rawTool, normalizedTool string, declared []domain.Installation, choices []domain.InventoryChoice) *domain.Installation {
	var missing []domain.Installation
	for _, inst := range declared {
		// A tool the owner excluded or has not accepted is refused for that reason.
		if domain.InstallationMissingCredential(inst) && OwnerKeptOutState(inst, choices) == "" {
			missing = append(missing, inst)
		}
	}
	return MatchInstalledTool(rawTool, normalizedTool, missing)
}
