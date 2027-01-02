package domain

import (
	"path"
	"strings"
	"time"
)

type ReinforcementMachine struct {
	MachineID       int64
	MachineName     string
	ConnectorSeenAt *time.Time
	SessionSeenAt   *time.Time
	DeclaredRepos   []string
}

func (machine ReinforcementMachine) DeclaresRepo(repo string) bool {
	wanted := strings.TrimPrefix(cleanSlashPath(repo), "./")
	if wanted == "" {
		return true
	}
	wantedKey := normalizeRepoRefKey(wanted)
	for _, entry := range machine.DeclaredRepos {
		cleaned := cleanSlashPath(entry)
		if cleaned == "" {
			continue
		}
		if cleaned == wanted || strings.HasSuffix(cleaned, "/"+wanted) {
			return true
		}
		entryKey := normalizeRepoRefKey(cleaned)
		if entryKey == wantedKey || strings.HasSuffix(entryKey, "/"+wantedKey) {
			return true
		}
		if base := path.Base(cleaned); base != "." && base != "/" && normalizeRepoRefKey(base) == wantedKey {
			return true
		}
	}
	return false
}

func cleanSlashPath(raw string) string {
	cleaned := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	for len(cleaned) > 1 && strings.HasSuffix(cleaned, "/") {
		cleaned = strings.TrimSuffix(cleaned, "/")
	}
	return cleaned
}

func normalizeRepoRefKey(raw string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(raw)), "-", "_")
}
