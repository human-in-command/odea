package domain

import (
	"strings"
	"time"

	"odea/shared/apiv3"
)

type TerminateMode = apiv3.TerminateMode

const (
	TerminateModeProcess   = apiv3.TerminateModeProcess
	TerminateModeAgoraOnly = apiv3.TerminateModeAgoraOnly
	TerminateModeNone      = apiv3.TerminateModeNone

	DeadSessionInactiveAfter = 15 * time.Minute
)

func AllTerminateModes() []TerminateMode { return apiv3.AllTerminateModes() }

func normalizeInventoryKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "depot", "repository":
		return "repository"
	case "racine", "root":
		return "root"
	case "racine_confiance", "trusted_root":
		return "trusted_root"
	case "outil", "tool":
		return "tool"
	default:
		return strings.ToLower(strings.TrimSpace(kind))
	}
}

func normalizeInventoryState(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "confirme", "confirmed":
		return "confirmed"
	case "exclu", "excluded":
		return "excluded"
	case "detecte", "detected":
		return "detected"
	case "supprime", "supprimé", "removed":
		return "removed"
	default:
		return strings.ToLower(strings.TrimSpace(state))
	}
}

type ToolDecisions map[string]string

func ToolDecisionsOf(choices []InventoryChoice) ToolDecisions {
	out := ToolDecisions{}
	for _, c := range choices {
		if normalizeInventoryKind(c.Kind) != "tool" {
			continue
		}
		state := normalizeInventoryState(c.State)
		for _, name := range []string{c.Key, NormalizeToolAlias(c.Key)} {
			if k := strings.ToLower(strings.TrimSpace(name)); k != "" {
				out[k] = state
			}
		}
	}
	return out
}

// A tool found on a machine where the owner decided for others is 'detected': it waits, and the connector refuses to launch it.
// Without any decision on the machine the state is ” and the connector answers.
func (d ToolDecisions) StateOf(tool string) string {
	for _, name := range []string{tool, NormalizeToolAlias(tool)} {
		if st, ok := d[strings.ToLower(strings.TrimSpace(name))]; ok {
			return st
		}
	}
	if len(d) == 0 {
		return ""
	}
	return "detected"
}

func CheckRepositoryApproval(repoKey string, choices []InventoryChoice) (bool, string) {
	key := cleanRepoPathKey(repoKey)
	if key == "" {
		return false, ""
	}
	switch inventoryChoiceState(key, choices) {
	case "confirmed":
		return true, ""
	case "excluded":
		return false, ""
	}
	return trustedRootCover(key, choices)
}

func inventoryChoiceState(key string, choices []InventoryChoice) string {
	for _, c := range CollapseChoiceSpellings(choices) {
		if normalizeInventoryKind(c.Kind) != "repository" {
			continue
		}
		ck := cleanRepoPathKey(c.Key)
		if ck != key {
			continue
		}
		switch normalizeInventoryState(c.State) {
		case "confirmed":
			return "confirmed"
		case "excluded":
			return "excluded"
		}
	}
	return ""
}

func trustedRootCover(key string, choices []InventoryChoice) (bool, string) {
	confirmedRoots := make(map[string]bool)
	trustedRoots := make(map[string]bool)
	for _, c := range CollapseChoiceSpellings(choices) {
		ck := cleanRepoPathKey(c.Key)
		if ck == "" {
			continue
		}
		st := normalizeInventoryState(c.State)
		if st != "confirmed" {
			continue
		}
		switch normalizeInventoryKind(c.Kind) {
		case "root":
			confirmedRoots[ck] = true
		case "trusted_root":
			trustedRoots[ck] = true
		}
	}
	for root := range confirmedRoots {
		if trustedRoots[root] && PathUnderRoot(key, root) {
			return true, root
		}
	}
	return false, ""
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

type SessionTerminationState struct {
	DeliveryBlocked string
	LastSeenAt      time.Time
	EndedAt         *time.Time
}

// Ownership is verified separately from this check.
func CanTerminateSession(actor Actor, targetSessionID, targetMachineID int64, actorLineage []int64, targetLaunchRequesters []int64) bool {
	if actor.Kind == ActorOperator {
		return true
	}
	if actor.Kind == ActorMachine {
		return CheckSessionScope(actor, targetMachineID) == nil
	}
	if actor.Kind != ActorSession || actor.SessionID <= 0 {
		return false
	}
	inLineage := make(map[int64]bool, len(actorLineage)+1)
	inLineage[actor.SessionID] = true
	for _, id := range actorLineage {
		if id > 0 {
			inLineage[id] = true
		}
	}
	if inLineage[targetSessionID] {
		return true
	}
	for _, reqID := range targetLaunchRequesters {
		if reqID > 0 && inLineage[reqID] {
			return true
		}
	}
	return false
}

type SessionLineageMember struct {
	ID      int64
	EndedAt *time.Time
}

func ResolveActiveLineageSession(originSessionID int64, members []SessionLineageMember) (int64, bool) {
	var bestSuccessor int64
	var bestOther int64
	for _, m := range members {
		if m.ID <= 0 || m.EndedAt != nil {
			continue
		}
		if m.ID == originSessionID {
			return m.ID, true
		}
		if m.ID > originSessionID && m.ID > bestSuccessor {
			bestSuccessor = m.ID
		} else if m.ID > bestOther {
			bestOther = m.ID
		}
	}
	if bestSuccessor > 0 {
		return bestSuccessor, true
	}
	if bestOther > 0 {
		return bestOther, true
	}
	return 0, false
}

// A delivery-blocked session is unreachable rather than dead.
// A declared wake-up does not count: its declaration stays in the database after the connector stops serving the session, while serving it keeps lastSeen recent.
func IsSessionProcessDead(
	st SessionTerminationState,
	presenceLastSeen *time.Time,
	pulseState string,
	now time.Time,
	inactiveAfter time.Duration,
) bool {
	if strings.TrimSpace(st.DeliveryBlocked) != "" {
		return false
	}
	ps := strings.ToLower(strings.TrimSpace(pulseState))
	if ps == "alive_idle" || ps == "alive_busy" {
		return false
	}
	if ps == "dead" || ps == "unreachable" || ps == "inactive" || ps == "injoignable" {
		return true
	}
	if inactiveAfter <= 0 {
		inactiveAfter = DeadSessionInactiveAfter
	}
	lastSeen := st.LastSeenAt
	if presenceLastSeen != nil && presenceLastSeen.After(lastSeen) {
		lastSeen = *presenceLastSeen
	}
	if lastSeen.IsZero() {
		return false
	}
	if now.Sub(lastSeen) >= inactiveAfter {
		return true
	}
	return false
}
