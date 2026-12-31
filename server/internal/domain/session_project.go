package domain

import (
	"sort"
	"strings"
)

type ProjectIndexRepo struct {
	ID           int64
	CanonicalKey string
	DisplayName  string
	SheetTitle   string
	MergedIntoID *int64
	Spaces       []string
	AllSpaces    bool
	ClientZDR    bool
	NoSupervised bool
}

type ProjectIndexPresence struct {
	RepositoryID int64
	MachineID    int64
	Path         string
}

type SessionProjectInput struct {
	RepositoryID *int64
	Remote       string
	RepoRoot     string
	CWD          string
	AgentRepo    string
	MachineID    int64
}

type ProjectIndex struct {
	byID      map[int64]ProjectIndexRepo
	byKey     map[string]int64
	forge     map[string]string
	presences map[int64][]ProjectIndexPresence
	active    []ProjectIndexRepo
	pathsOf   map[int64][]string
}

func NewProjectIndex(repos []ProjectIndexRepo, keyAliases map[string]int64, forgeAliases map[string]string, presences []ProjectIndexPresence) *ProjectIndex {
	x := &ProjectIndex{
		byID:      make(map[int64]ProjectIndexRepo, len(repos)),
		byKey:     make(map[string]int64, len(repos)+len(keyAliases)),
		forge:     forgeAliases,
		presences: make(map[int64][]ProjectIndexPresence),
		pathsOf:   make(map[int64][]string),
	}
	for _, r := range repos {
		x.byID[r.ID] = r
		if k := strings.ToLower(strings.TrimSpace(r.CanonicalKey)); k != "" {
			x.byKey[k] = r.ID
		}
		if r.MergedIntoID == nil {
			x.active = append(x.active, r)
		}
	}
	for k, id := range keyAliases {
		k = strings.ToLower(strings.TrimSpace(k))
		if _, taken := x.byKey[k]; k != "" && !taken {
			x.byKey[k] = id
		}
	}
	for _, p := range presences {
		if r, ok := x.byID[p.RepositoryID]; !ok || r.MergedIntoID != nil {
			continue
		}
		x.presences[p.MachineID] = append(x.presences[p.MachineID], p)
		x.pathsOf[p.RepositoryID] = append(x.pathsOf[p.RepositoryID], p.Path)
	}
	return x
}

func (x *ProjectIndex) activeOf(id int64) (ProjectIndexRepo, bool) {
	r, ok := x.byID[id]
	for hops := 0; ok && r.MergedIntoID != nil && hops < 5; hops++ {
		next, found := x.byID[*r.MergedIntoID]
		if !found {
			break
		}
		r = next
	}
	return r, ok
}

func cleanPresencePath(p string) string {
	return strings.ToLower(strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/"))
}

func lastSegment(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.LastIndex(s, "/"); idx >= 0 {
		s = s[idx+1:]
	}
	return strings.TrimSpace(s)
}

// A merged project's surviving record can carry a canonical key ending in another project's name,
// so the display name is the source of the island name.
func ProjectIslandKey(p ProjectIndexRepo) string {
	k := lastSegment(p.DisplayName)
	if k == "" {
		k = lastSegment(p.CanonicalKey)
	}
	if k == "" {
		return ""
	}
	return NormalizeRepositorySlug(k)
}

func (x *ProjectIndex) Resolve(in SessionProjectInput) (ProjectIndexRepo, bool) {
	if x == nil {
		return ProjectIndexRepo{}, false
	}
	if in.RepositoryID != nil {
		// an explicit link wins: to another user's repository, the session is not in one
		// of the user's projects, whatever its folder or name say.
		return x.activeOf(*in.RepositoryID)
	}
	if key := NormalizeRemote(in.Remote, x.forge); key != "" {
		if id, ok := x.byKey[strings.ToLower(key)]; ok {
			if r, ok := x.activeOf(id); ok {
				return r, true
			}
		}
	}
	var cwds []string
	for _, c := range []string{in.RepoRoot, in.CWD} {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		cwds = append(cwds, c)
		clean := cleanPresencePath(c)
		bestID, bestLen := int64(0), -1
		for _, p := range x.presences[in.MachineID] {
			pp := cleanPresencePath(p.Path)
			if pp == "" {
				continue
			}
			if (clean == pp || strings.HasPrefix(clean, pp+"/")) && len(pp) > bestLen {
				bestID, bestLen = p.RepositoryID, len(pp)
			}
		}
		if bestID != 0 {
			return x.activeOf(bestID)
		}
	}
	for _, c := range cwds {
		clean := cleanPresencePath(c)
		bestID, bestLen := int64(0), -1
		for _, r := range x.active {
			for _, p := range x.pathsOf[r.ID] {
				pp := cleanPresencePath(p)
				if pp == "" {
					continue
				}
				if (clean == pp || strings.HasPrefix(clean, pp+"/")) && len(pp) > bestLen {
					bestID, bestLen = r.ID, len(pp)
				}
			}
		}
		if bestID != 0 {
			return x.activeOf(bestID)
		}
	}
	for _, r := range x.active {
		if AgentMatchesRepository(in.AgentRepo, cwds, r.DisplayName, x.pathsOf[r.ID]) {
			return r, true
		}
	}
	// This context-only fallback never widens AgentMatchesRepository,
	// which gates sheet write and verify permissions.
	for _, cwd := range cwds {
		slug := NormalizeRepoSlug(SessionRepoName(cwd, ""))
		if slug == "" {
			continue
		}
		for _, r := range x.active {
			if targetSlug := NormalizeRepoSlug(r.DisplayName); targetSlug != "" && targetSlug == slug {
				return r, true
			}
		}
	}
	return ProjectIndexRepo{}, false
}

// Active participants decide alone: when some are active but none resolves to one of the user's projects,
// the thread stays unclassified, so the filter never hides it on the strength of departed sessions.
// Historical sessions decide only when the thread has no active agent participant.
func DeriveThreadContext(current, historical []ProjectIndexRepo, hasCurrent bool) (spaces SpaceSet, projects []string) {
	chosen := current
	if !hasCurrent && len(chosen) == 0 {
		chosen = historical
	}
	if len(chosen) == 0 {
		return SpaceSet{Keys: []string{}}, []string{}
	}
	byID := make(map[int64]ProjectIndexRepo, len(chosen))
	for _, p := range chosen {
		byID[p.ID] = p
	}
	sets := make([]SpaceSet, 0, len(byID))
	names := make([]string, 0, len(byID))
	for _, p := range byID {
		sets = append(sets, SpaceSet{Keys: p.Spaces, AllSpaces: p.AllSpaces})
		names = append(names, p.DisplayName)
	}
	sort.Strings(names)
	return ThreadSpaceSet(sets), names
}
