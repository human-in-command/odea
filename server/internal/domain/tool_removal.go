package domain

import "strings"

func IsToolRemoved(state string) bool {
	return normalizeInventoryState(state) == "removed"
}

func IsToolAbsent(caps []byte) bool {
	return strings.EqualFold(strings.TrimSpace(string(ReadCapabilities(caps).State)), "absent")
}

func ReinstalledRemovedTools(choices []InventoryChoice, installedTools []string) []string {
	if len(choices) == 0 || len(installedTools) == 0 {
		return nil
	}
	installed := make(map[string]bool, len(installedTools)*2)
	for _, raw := range installedTools {
		for _, candidate := range []string{raw, NormalizeToolAlias(raw)} {
			if k := strings.ToLower(strings.TrimSpace(candidate)); k != "" {
				installed[k] = true
			}
		}
	}
	if len(installed) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var reset []string
	for _, c := range choices {
		if normalizeInventoryKind(c.Kind) != "tool" || !IsToolRemoved(c.State) {
			continue
		}
		matched := false
		for _, candidate := range []string{c.Key, NormalizeToolAlias(c.Key)} {
			if k := strings.ToLower(strings.TrimSpace(candidate)); k != "" && installed[k] {
				matched = true
				break
			}
		}
		if matched && !seen[c.Key] {
			seen[c.Key] = true
			reset = append(reset, c.Key)
		}
	}
	return reset
}
