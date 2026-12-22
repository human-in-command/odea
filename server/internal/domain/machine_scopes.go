package domain

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"odea/shared/apiv3"
)

const (
	maxDeclaredScopes    = 200
	maxScopeNameLength   = 255
	maxProcessNameLength = 64
)

// NormalizeMachineScopes keeps what a connector may declare about its ownerless
// scopes: known states and kinds, and names that are safe to put in a command.
// nil in, or an unknown state: nothing is stored.
func NormalizeMachineScopes(in *apiv3.MachineScopes) *apiv3.MachineScopes {
	if in == nil {
		return nil
	}
	if !slices.Contains(apiv3.AllScopesStates(), in.State) {
		return nil
	}
	out := &apiv3.MachineScopes{State: in.State, Items: []apiv3.OwnerlessScope{}}
	for _, item := range in.Items {
		if len(out.Items) == maxDeclaredScopes {
			break
		}
		known := slices.Contains(apiv3.AllScopeKinds(), item.Kind)
		if in.State != apiv3.ScopesStateOK || !known || !validScopeName(item.Name) || item.Processes < 1 {
			continue
		}
		item.MainProcess = processName(item.MainProcess)
		if item.StartedAt != nil {
			if _, err := time.Parse(time.RFC3339, *item.StartedAt); err != nil {
				item.StartedAt = nil
			}
		}
		if item.MemoryBytes != nil && *item.MemoryBytes < 0 {
			item.MemoryBytes = nil
		}
		out.Items = append(out.Items, item)
	}
	return out
}

// validScopeName: the characters of a systemd unit name, never read as an option.
func validScopeName(name string) bool {
	if name == "" || len(name) > maxScopeNameLength || strings.HasPrefix(name, "-") {
		return false
	}
	return strings.IndexFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(":_.-", r))
	}) < 0
}

// processName: a short printable name, never a command line.
func processName(s string) string {
	runes := []rune(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s))
	if len(runes) > maxProcessNameLength {
		runes = runes[:maxProcessNameLength]
	}
	return string(runes)
}
