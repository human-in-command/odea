package machines

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"sort"
	"strings"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

// RepoApprovalRefusalInput carries the details of a repository_not_approved spawn refusal.
type RepoApprovalRefusalInput struct {
	ActorUserID    int64
	ActorMachineID int64
	MachineName    string
	Tool           string
	RepoName       string
	RawPath        string
	Now            time.Time
}

// RepoApprovalRefusalResult describes whether a refusal was recorded and its resolved target.
type RepoApprovalRefusalResult struct {
	Recorded    bool
	MachineID   int64
	MachineName string
	OwnerUserID int64
	Key         string
	Path        string
	Name        string
	Tool        string
	RequestedAt time.Time
}

// PendingRefusedRepo represents an in-memory refused repository awaiting approval.
type PendingRefusedRepo struct {
	MachineID   int64
	Key         string
	Path        string
	Name        string
	Tool        string
	RequestedAt time.Time
}

// StaleRefusedRepoKey identifies an in-memory refusal that is now confirmed, excluded,
// covered by a trusted root, or ignored.
type StaleRefusedRepoKey struct {
	MachineID int64
	Key       string
}

// UnapprovedRepoCandidate is a sorted, deduplicated unapproved repository candidate.
type UnapprovedRepoCandidate struct {
	MachineID   int64
	Machine     string
	Key         string
	Path        string
	Name        string
	Tools       []string
	RequestedAt *time.Time
}

// UnapprovedReposResult holds the unapproved repository candidates and any stale in-memory keys.
type UnapprovedReposResult struct {
	Candidates       []UnapprovedRepoCandidate
	StaleRefusedKeys []StaleRefusedRepoKey
	MachineNames     map[int64]string
}

// RecordRepositoryApprovalRefusal validates and persists a repository_not_approved
// refusal into the target installation's capabilities so it survives restarts.
func (s *Service) RecordRepositoryApprovalRefusal(
	ctx context.Context,
	in RepoApprovalRefusalInput,
) (RepoApprovalRefusalResult, error) {
	rawPath := strings.TrimSpace(in.RawPath)
	key := domain.CanonicalRepoPathKey(rawPath)
	if key == "" {
		return RepoApprovalRefusalResult{}, nil
	}
	machineName := strings.TrimSpace(in.MachineName)
	tool := strings.TrimSpace(in.Tool)
	repoName := strings.TrimSpace(in.RepoName)
	if repoName == "" {
		repoName = repoApprovalBaseName(key)
	}

	lookupOwner := in.ActorUserID
	if lookupOwner <= 0 && in.ActorMachineID > 0 {
		if oid, err := s.stores.RepoApprovals.GetMachineOwnerUserID(ctx, in.ActorMachineID); err == nil {
			lookupOwner = oid
		}
	}
	target, err := s.stores.RepoApprovals.FindActiveMachineForApproval(ctx, lookupOwner, machineName, in.ActorMachineID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return RepoApprovalRefusalResult{}, nil
		}
		return RepoApprovalRefusalResult{}, err
	}
	if target.MachineID <= 0 || target.OwnerUserID <= 0 {
		return RepoApprovalRefusalResult{}, nil
	}

	if state, stErr := s.stores.RepoApprovals.GetRepositoryInventoryChoiceState(ctx, target.MachineID, key); stErr == nil {
		norm := strings.ToLower(strings.TrimSpace(state))
		if norm == "confirmed" || norm == "excluded" {
			return RepoApprovalRefusalResult{}, nil
		}
	}
	if ignoredKeys, igErr := s.stores.RepoApprovals.ListIgnoredRepoKeysForMachine(ctx, target.MachineID); igErr == nil {
		for _, k := range ignoredKeys {
			if k == rawPath || domain.SameRepoPath(k, key) {
				return RepoApprovalRefusalResult{}, nil
			}
		}
	}

	now := in.Now.UTC()
	s.persistRefusedRepoInInstallationCaps(ctx, target.MachineID, tool, key, rawPath, repoName, now)

	return RepoApprovalRefusalResult{
		Recorded:    true,
		MachineID:   target.MachineID,
		MachineName: target.MachineName,
		OwnerUserID: target.OwnerUserID,
		Key:         key,
		Path:        rawPath,
		Name:        repoName,
		Tool:        tool,
		RequestedAt: now,
	}, nil
}

func (s *Service) persistRefusedRepoInInstallationCaps(
	ctx context.Context,
	machineID int64,
	tool, key, rawPath, repoName string,
	now time.Time,
) {
	if machineID <= 0 || key == "" {
		return
	}
	inst, err := s.stores.RepoApprovals.FindInstallationForRepoApproval(ctx, machineID, tool)
	if err != nil || inst.ID == 0 {
		return
	}
	// The document is rewritten whole: its other keys stay as they are.
	caps := make(map[string]json.RawMessage)
	if len(inst.Capabilities) > 0 {
		_ = json.Unmarshal(inst.Capabilities, &caps)
	}
	if caps == nil {
		caps = make(map[string]json.RawMessage)
	}
	repos := domain.ReadCapabilities(inst.Capabilities).Repositories
	found := false
	nowStr := now.Format(time.RFC3339Nano)
	for i, item := range repos {
		repo, _ := apiv3.DecodeStoredRepository(item)
		if domain.CanonicalRepoPathKey(repo.Path) != key {
			continue
		}
		var entry map[string]json.RawMessage
		if json.Unmarshal(item, &entry) != nil || entry == nil {
			continue
		}
		stamp, err := json.Marshal(nowStr)
		if err != nil {
			return
		}
		entry["requested_at"] = stamp
		updated, err := json.Marshal(entry)
		if err != nil {
			return
		}
		repos[i] = updated
		found = true
		break
	}
	if !found {
		added, err := json.Marshal(apiv3.StoredRepositoryRefusal{Name: repoName, Path: rawPath, RequestedAt: nowStr})
		if err != nil {
			return
		}
		repos = append(repos, added)
	}
	listed, err := json.Marshal(repos)
	if err != nil {
		return
	}
	caps["repositories"] = listed
	updatedRaw, mErr := json.Marshal(caps)
	if mErr != nil {
		return
	}
	_ = s.stores.RepoApprovals.UpdateInstallationCapabilities(ctx, inst.ID, updatedRaw)
}

// ListUnapprovedRepositories returns unapproved repositories across all active
// machines owned by ownerUserID, merged with in-memory refused repositories.
func (s *Service) ListUnapprovedRepositories(
	ctx context.Context,
	ownerUserID int64,
	inMemoryRefused []PendingRefusedRepo,
) UnapprovedReposResult {
	if ownerUserID <= 0 {
		return UnapprovedReposResult{}
	}
	machines, err := s.stores.RepoInventory.ListOwnedActiveMachineNames(ctx, ownerUserID)
	if err != nil || len(machines) == 0 {
		return UnapprovedReposResult{}
	}

	machineNames := make(map[int64]string, len(machines))
	machineIDs := make([]int64, 0, len(machines))
	for _, m := range machines {
		if m.ID > 0 {
			machineNames[m.ID] = m.Name
			machineIDs = append(machineIDs, m.ID)
		}
	}
	if len(machineIDs) == 0 {
		return UnapprovedReposResult{}
	}

	choices, _ := s.stores.RepoInventory.ListInventoryChoicesForMachines(ctx, machineIDs)
	ignored, _ := s.stores.RepoInventory.ListIgnoredReposForMachines(ctx, machineIDs)
	installs, _ := s.stores.RepoInventory.ListInstallationsCapsForMachines(ctx, machineIDs)

	inv := classifyMachineInventoryChoices(choices)
	ignoredRepos := buildIgnoredReposMap(ignored)

	candidates := make(map[StaleRefusedRepoKey]*repoCandidateAcc)
	mergeInstallationRepoCandidates(candidates, machineNames, inv.toolState, installs)
	for _, dc := range inv.detectedChoices {
		overrideName := dc.requestedName != ""
		name := dc.requestedName
		if name == "" {
			name = repoApprovalBaseName(dc.key)
		}
		upsertRepoCandidate(candidates, machineNames, dc.machineID, dc.key, dc.key, name, "", dc.requestedAt, overrideName)
	}
	for _, rec := range inMemoryRefused {
		ts := rec.RequestedAt
		upsertRepoCandidate(candidates, machineNames, rec.MachineID, rec.Key, rec.Path, rec.Name, rec.Tool, &ts, false)
	}

	filtered, stale := filterUnapprovedRepoCandidates(candidates, inv.repoState, inv.trustedRoots, ignoredRepos)
	sortUnapprovedRepoCandidates(filtered)

	return UnapprovedReposResult{
		Candidates:       toUnapprovedRepoCandidates(filtered),
		StaleRefusedKeys: stale,
		MachineNames:     machineNames,
	}
}

type detectedRepoChoice struct {
	machineID     int64
	key           string
	requestedAt   *time.Time
	requestedName string
}

type classifiedInventoryChoices struct {
	toolState       map[int64]map[string]string
	repoState       map[int64]map[string]string
	detectedChoices []detectedRepoChoice
	trustedRoots    map[int64][]string
}

func classifyMachineInventoryChoices(rows []machinesports.RepoApprovalInventoryChoiceRow) classifiedInventoryChoices {
	out := classifiedInventoryChoices{
		toolState:    make(map[int64]map[string]string),
		repoState:    make(map[int64]map[string]string),
		trustedRoots: make(map[int64][]string),
	}
	for _, r := range rows {
		kind := strings.ToLower(strings.TrimSpace(r.Kind))
		st := strings.ToLower(strings.TrimSpace(r.State))
		switch kind {
		case "tool":
			if out.toolState[r.MachineID] == nil {
				out.toolState[r.MachineID] = make(map[string]string)
			}
			out.toolState[r.MachineID][strings.ToLower(strings.TrimSpace(r.Key))] = st
		case "repository":
			ck := domain.CanonicalRepoPathKey(r.Key)
			if ck == "" {
				continue
			}
			if out.repoState[r.MachineID] == nil {
				out.repoState[r.MachineID] = make(map[string]string)
			}
			out.repoState[r.MachineID][ck] = st
			if st == "detected" {
				var reqName string
				if r.RequestedName != nil {
					reqName = strings.TrimSpace(*r.RequestedName)
				}
				out.detectedChoices = append(out.detectedChoices, detectedRepoChoice{
					machineID:     r.MachineID,
					key:           ck,
					requestedAt:   r.RequestedAt,
					requestedName: reqName,
				})
			}
		case "trusted_root":
			if st == "confirmed" {
				if ck := domain.CanonicalRepoPathKey(r.Key); ck != "" {
					out.trustedRoots[r.MachineID] = append(out.trustedRoots[r.MachineID], ck)
				}
			}
		}
	}
	return out
}

func buildIgnoredReposMap(rows []machinesports.MachineIgnoredRepoRow) map[int64]map[string]bool {
	out := make(map[int64]map[string]bool)
	for _, r := range rows {
		if out[r.MachineID] == nil {
			out[r.MachineID] = make(map[string]bool)
		}
		out[r.MachineID][strings.TrimSpace(r.Key)] = true
		out[r.MachineID][domain.RepoPathKey(r.Key)] = true
	}
	return out
}

type repoCandidateAcc struct {
	machineID   int64
	machine     string
	key         string
	path        string
	name        string
	tools       map[string]bool
	requestedAt *time.Time
}

func upsertRepoCandidate(
	candidates map[StaleRefusedRepoKey]*repoCandidateAcc,
	machineNames map[int64]string,
	mid int64,
	key, rawPath, name, tool string,
	reqAt *time.Time,
	overrideName bool,
) {
	mName := machineNames[mid]
	if key == "" || mName == "" {
		return
	}
	k := StaleRefusedRepoKey{MachineID: mid, Key: key}
	c := candidates[k]
	if c == nil {
		p := strings.TrimSpace(rawPath)
		if p == "" {
			p = key
		}
		n := strings.TrimSpace(name)
		if n == "" {
			n = repoApprovalBaseName(key)
		}
		c = &repoCandidateAcc{
			machineID: mid,
			machine:   mName,
			key:       key,
			path:      p,
			name:      n,
			tools:     make(map[string]bool),
		}
		candidates[k] = c
	} else {
		if trimmed := strings.TrimSpace(name); trimmed != "" && (overrideName || c.name == "") {
			c.name = trimmed
		}
		if c.path == "" && strings.TrimSpace(rawPath) != "" {
			c.path = strings.TrimSpace(rawPath)
		}
	}
	if t := strings.TrimSpace(tool); t != "" {
		c.tools[t] = true
	}
	if reqAt != nil && !reqAt.IsZero() {
		ts := reqAt.UTC()
		if c.requestedAt == nil || ts.After(*c.requestedAt) {
			c.requestedAt = &ts
		}
	}
}

func mergeInstallationRepoCandidates(
	candidates map[StaleRefusedRepoKey]*repoCandidateAcc,
	machineNames map[int64]string,
	toolState map[int64]map[string]string,
	installs []machinesports.MachineInstallationCapsRow,
) {
	for _, inst := range installs {
		if toolState[inst.MachineID] != nil && toolState[inst.MachineID][strings.ToLower(strings.TrimSpace(inst.Tool))] == "excluded" {
			continue
		}
		if isInstallationAbsent(inst.Capabilities) {
			continue
		}
		reqAtByKey := extractRepoRequestedAtMap(inst.Capabilities)
		for _, repo := range domain.ExtractDeclaredRepos(inst.Capabilities) {
			ck := domain.CanonicalRepoPathKey(repo.Path)
			if ck == "" {
				continue
			}
			var reqAt *time.Time
			if ts, ok := reqAtByKey[ck]; ok {
				t := ts
				reqAt = &t
			}
			upsertRepoCandidate(candidates, machineNames, inst.MachineID, ck, repo.Path, repo.Name, inst.Tool, reqAt, false)
		}
	}
}

func isInstallationAbsent(rawCaps []byte) bool {
	state := domain.ReadCapabilities(rawCaps).State
	return strings.EqualFold(strings.TrimSpace(string(state)), "absent")
}

func extractRepoRequestedAtMap(rawCaps []byte) map[string]time.Time {
	if len(rawCaps) == 0 {
		return nil
	}
	out := make(map[string]time.Time)
	for _, item := range domain.ReadCapabilities(rawCaps).RepositoryEntries() {
		repo, _ := apiv3.DecodeStoredRepository(item)
		key := domain.CanonicalRepoPathKey(repo.Path)
		if key == "" || repo.RequestedAt == "" {
			continue
		}
		ts, err := time.Parse(time.RFC3339Nano, repo.RequestedAt)
		if err != nil {
			continue
		}
		ts = ts.UTC()
		if prev, ok := out[key]; !ok || ts.After(prev) {
			out[key] = ts
		}
	}
	return out
}

func filterUnapprovedRepoCandidates(
	candidates map[StaleRefusedRepoKey]*repoCandidateAcc,
	repoState map[int64]map[string]string,
	trustedRoots map[int64][]string,
	ignoredRepos map[int64]map[string]bool,
) ([]*repoCandidateAcc, []StaleRefusedRepoKey) {
	filtered := make([]*repoCandidateAcc, 0, len(candidates))
	var stale []StaleRefusedRepoKey
	for _, c := range candidates {
		if isRepoExcludedOrCovered(c, repoState, trustedRoots, ignoredRepos) {
			stale = append(stale, StaleRefusedRepoKey{MachineID: c.machineID, Key: c.key})
			continue
		}
		filtered = append(filtered, c)
	}
	return filtered, stale
}

func isRepoIgnored(c *repoCandidateAcc, ignoredRepos map[int64]map[string]bool) bool {
	return ignoredRepos[c.machineID] != nil && (ignoredRepos[c.machineID][c.key] || ignoredRepos[c.machineID][c.path])
}

func isRepoExcludedOrCovered(
	c *repoCandidateAcc,
	repoState map[int64]map[string]string,
	trustedRoots map[int64][]string,
	ignoredRepos map[int64]map[string]bool,
) bool {
	if repoState[c.machineID] != nil {
		st := repoState[c.machineID][c.key]
		if st == "confirmed" || st == "excluded" {
			return true
		}
		if st == "detected" && c.requestedAt != nil && !c.requestedAt.IsZero() {
			return isRepoIgnored(c, ignoredRepos)
		}
	}
	for _, root := range trustedRoots[c.machineID] {
		if domain.PathUnderRoot(c.key, root) {
			return true
		}
	}
	return isRepoIgnored(c, ignoredRepos)
}

func sortUnapprovedRepoCandidates(filtered []*repoCandidateAcc) {
	sort.Slice(filtered, func(i, j int) bool {
		a, b := filtered[i], filtered[j]
		aHas := a.requestedAt != nil && !a.requestedAt.IsZero()
		bHas := b.requestedAt != nil && !b.requestedAt.IsZero()
		if aHas != bHas {
			return aHas
		}
		if aHas && !a.requestedAt.Equal(*b.requestedAt) {
			return a.requestedAt.After(*b.requestedAt)
		}
		if a.machine != b.machine {
			return a.machine < b.machine
		}
		if a.name != b.name {
			return a.name < b.name
		}
		return a.key < b.key
	})
}

func toUnapprovedRepoCandidates(filtered []*repoCandidateAcc) []UnapprovedRepoCandidate {
	out := make([]UnapprovedRepoCandidate, 0, len(filtered))
	for _, c := range filtered {
		tools := make([]string, 0, len(c.tools))
		for tName := range c.tools {
			tools = append(tools, tName)
		}
		sort.Strings(tools)
		out = append(out, UnapprovedRepoCandidate{
			MachineID:   c.machineID,
			Machine:     c.machine,
			Key:         c.key,
			Path:        c.path,
			Name:        c.name,
			Tools:       tools,
			RequestedAt: c.requestedAt,
		})
	}
	return out
}

func repoApprovalBaseName(p string) string {
	clean := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
	if clean == "" {
		return ""
	}
	base := path.Base(clean)
	if base == "." || base == "/" {
		return clean
	}
	return base
}
