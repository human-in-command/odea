package domain

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
)

const (
	duplicateResetTolerance = 2 * time.Minute
	duplicateResetLookback  = 6 * time.Hour
)

func isAccountUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func AccountKeyLocality(key string, machines []string, mainMachine string) (stable bool, localTo *string) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return false, nil
	}
	if idx := strings.Index(trimmed, ":machine:"); idx >= 0 {
		rest := strings.TrimSpace(trimmed[idx+len(":machine:"):])
		if rest == "" {
			return false, nil
		}
		return false, &rest
	}
	if strings.Contains(trimmed, ":ancien:") || strings.HasSuffix(strings.ToLower(trimmed), ":default") {
		return false, nil
	}
	parts := strings.Split(trimmed, ":")
	if len(parts) == 3 {
		scopeSeg := strings.ToLower(strings.TrimSpace(parts[1]))
		idSeg := strings.TrimSpace(parts[2])
		if scopeSeg != "user" && scopeSeg != "account" && scopeSeg != "key" &&
			!isAccountUUID(scopeSeg) && isAccountUUID(idSeg) {
			if main := strings.TrimSpace(mainMachine); main != "" {
				return false, &main
			}
			if len(machines) == 1 {
				if m := strings.TrimSpace(machines[0]); m != "" {
					return false, &m
				}
			}
			return false, nil
		}
	}
	return true, nil
}

func MergeAccountMachineCapabilities(targetCaps, sourceCaps []byte) []byte {
	srcMachines := ReadCapabilities(sourceCaps).Machines
	if len(srcMachines) == 0 {
		return targetCaps
	}
	root := make(map[string]json.RawMessage)
	if len(targetCaps) > 0 {
		_ = json.Unmarshal(targetCaps, &root)
	}
	if root == nil {
		root = make(map[string]json.RawMessage)
	}
	dstMachines := ReadCapabilities(targetCaps).Machines
	merged := make(map[string]json.RawMessage, len(dstMachines)+len(srcMachines))
	for k, v := range dstMachines {
		merged[k] = v
	}
	changed := false
	for k, v := range srcMachines {
		if _, exists := merged[k]; !exists {
			merged[k] = v
			changed = true
		}
	}
	if !changed {
		return targetCaps
	}
	root["machines"] = storedValue(merged)
	b, err := json.Marshal(root)
	if err != nil {
		return targetCaps
	}
	return b
}

func RemoveMachineFromAccountCapabilities(caps []byte, machine string) []byte {
	target := strings.TrimSpace(machine)
	if target == "" || len(caps) == 0 {
		return caps
	}
	root := make(map[string]json.RawMessage)
	if json.Unmarshal(caps, &root) != nil || root == nil {
		return caps
	}
	machines := ReadCapabilities(caps).Machines
	if _, exists := machines[target]; !exists {
		return caps
	}
	remaining := make(map[string]json.RawMessage, len(machines))
	for k, v := range machines {
		if k != target {
			remaining[k] = v
		}
	}
	if len(remaining) == 0 {
		delete(root, "machines")
	} else {
		root["machines"] = storedValue(remaining)
	}
	if strings.TrimSpace(ReadCapabilities(caps).Main) == target {
		delete(root, "main")
	}
	b, err := json.Marshal(root)
	if err != nil {
		return caps
	}
	return b
}

type DuplicateQuotaWindow struct {
	Scope      string
	Window     string
	ResetsAt   *time.Time
	MeasuredAt time.Time
}

type DuplicateAccountCandidate struct {
	ID               int64
	OwnerUserID      int64
	Provider         string
	Key              string
	EffectiveTier    BillingTier
	Suspended        bool
	ManualOnly       bool
	StableIdentifier bool
	Machines         []string
	MachineConfirmed bool
	Quotas           []DuplicateQuotaWindow
}

type DuplicateAccountSuggestion struct {
	SourceID      int64
	TargetID      int64
	MatchedScope  string
	MatchedWindow string
}

type accountGroupKey struct {
	ownerID  int64
	provider string
}

type quotaWindowKey struct {
	scope  string
	window string
}

func validResetTimes(quotas []DuplicateQuotaWindow, now time.Time) map[quotaWindowKey]time.Time {
	cutoff := now.Add(-duplicateResetLookback)
	out := make(map[quotaWindowKey]time.Time)
	for _, q := range quotas {
		if q.ResetsAt == nil || q.ResetsAt.Year() <= 1970 || q.ResetsAt.Before(cutoff) {
			continue
		}
		key := quotaWindowKey{
			scope:  strings.ToLower(strings.TrimSpace(q.Scope)),
			window: strings.ToLower(strings.TrimSpace(ConnectorQuotaWindow(q.Window))),
		}
		if key.window == "" {
			continue
		}
		out[key] = q.ResetsAt.UTC()
	}
	return out
}

func duplicateWindowRank(w string) int {
	switch w {
	case "cycle", "month":
		return 4
	case "week":
		return 3
	case "day":
		return 2
	case "5h":
		return 1
	default:
		return 0
	}
}

func distinctCrossMachineFootprint(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	union := make(map[string]bool, len(a)+len(b))
	for _, m := range a {
		if t := strings.TrimSpace(m); t != "" {
			union[t] = true
		}
	}
	for _, m := range b {
		if t := strings.TrimSpace(m); t != "" {
			union[t] = true
		}
	}
	return len(union) >= 2
}

func matchQuotaResets(aResets, bResets map[quotaWindowKey]time.Time) (scope, window string, ok bool, conflict bool) {
	bestRank := -1
	for k, ta := range aResets {
		tb, exists := bResets[k]
		if !exists {
			continue
		}
		diff := ta.Sub(tb)
		if diff < 0 {
			diff = -diff
		}
		if diff > duplicateResetTolerance {
			return "", "", false, true
		}
		rank := duplicateWindowRank(k.window)
		if !ok || rank > bestRank || (rank == bestRank && (k.scope < scope || (k.scope == scope && k.window < window))) {
			bestRank = rank
			scope = k.scope
			window = k.window
			ok = true
		}
	}
	return scope, window, ok, false
}

func betterDuplicateTarget(a, b DuplicateAccountCandidate) bool {
	if a.StableIdentifier != b.StableIdentifier {
		return a.StableIdentifier
	}
	if a.MachineConfirmed != b.MachineConfirmed {
		return a.MachineConfirmed
	}
	if a.ManualOnly != b.ManualOnly {
		return !a.ManualOnly
	}
	if len(a.Machines) != len(b.Machines) {
		return len(a.Machines) > len(b.Machines)
	}
	if len(a.Quotas) != len(b.Quotas) {
		return len(a.Quotas) > len(b.Quotas)
	}
	return a.ID < b.ID
}

func DetectDuplicateAccounts(candidates []DuplicateAccountCandidate, now time.Time) []DuplicateAccountSuggestion {
	groups := make(map[accountGroupKey][]DuplicateAccountCandidate)
	resetsByID := make(map[int64]map[quotaWindowKey]time.Time)
	for _, c := range candidates {
		if c.ID <= 0 || c.Suspended || c.EffectiveTier != BillingTierPaid {
			continue
		}
		prov := strings.ToLower(strings.TrimSpace(c.Provider))
		if prov == "" {
			continue
		}
		resets := validResetTimes(c.Quotas, now)
		if len(resets) == 0 {
			continue
		}
		resetsByID[c.ID] = resets
		gk := accountGroupKey{ownerID: c.OwnerUserID, provider: prov}
		groups[gk] = append(groups[gk], c)
	}

	var out []DuplicateAccountSuggestion
	for _, group := range groups {
		if len(group) < 2 {
			continue
		}
		out = append(out, detectGroupDuplicates(group, resetsByID)...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SourceID < out[j].SourceID })
	return out
}

func detectGroupDuplicates(group []DuplicateAccountCandidate, resetsByID map[int64]map[quotaWindowKey]time.Time) []DuplicateAccountSuggestion {
	n := len(group)
	adj := make([][]int, n)
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			a, b := group[i], group[j]
			if a.StableIdentifier && b.StableIdentifier {
				continue
			}
			if !distinctCrossMachineFootprint(a.Machines, b.Machines) {
				continue
			}
			_, _, ok, conflict := matchQuotaResets(resetsByID[a.ID], resetsByID[b.ID])
			if ok && !conflict {
				adj[i] = append(adj[i], j)
				adj[j] = append(adj[j], i)
			}
		}
	}

	visited := make([]bool, n)
	var out []DuplicateAccountSuggestion
	for i := 0; i < n; i++ {
		if visited[i] || len(adj[i]) == 0 {
			continue
		}
		comp := collectComponent(i, adj, visited)
		out = append(out, suggestionsForComponent(comp, group, resetsByID)...)
	}
	return out
}

func collectComponent(start int, adj [][]int, visited []bool) []int {
	queue := []int{start}
	visited[start] = true
	var comp []int
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		comp = append(comp, cur)
		for _, nxt := range adj[cur] {
			if !visited[nxt] {
				visited[nxt] = true
				queue = append(queue, nxt)
			}
		}
	}
	return comp
}

func suggestionsForComponent(comp []int, group []DuplicateAccountCandidate, resetsByID map[int64]map[quotaWindowKey]time.Time) []DuplicateAccountSuggestion {
	if len(comp) < 2 {
		return nil
	}
	stableCount := 0
	for idxA, i := range comp {
		if group[i].StableIdentifier {
			stableCount++
		}
		for _, j := range comp[idxA+1:] {
			if _, _, _, conflict := matchQuotaResets(resetsByID[group[i].ID], resetsByID[group[j].ID]); conflict {
				return nil
			}
		}
	}
	if stableCount > 1 {
		return nil
	}
	targetIdx := comp[0]
	for _, idx := range comp[1:] {
		if betterDuplicateTarget(group[idx], group[targetIdx]) {
			targetIdx = idx
		}
	}
	target := group[targetIdx]
	var out []DuplicateAccountSuggestion
	for _, idx := range comp {
		if idx == targetIdx {
			continue
		}
		src := group[idx]
		if src.StableIdentifier {
			continue
		}
		sc, win, ok, conflict := matchQuotaResets(resetsByID[src.ID], resetsByID[target.ID])
		if !ok || conflict {
			continue
		}
		out = append(out, DuplicateAccountSuggestion{
			SourceID:      src.ID,
			TargetID:      target.ID,
			MatchedScope:  sc,
			MatchedWindow: win,
		})
	}
	return out
}
