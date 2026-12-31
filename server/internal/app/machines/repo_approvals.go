package machines

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type RepoApprovalRefusalInput struct {
	ActorUserID    int64
	ActorMachineID int64
	MachineName    string
	Tool           string
	DecidedBy      string
	RawPath        string
	Now            time.Time
}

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

type repoCandidateKey struct {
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
	RequestedAt time.Time
}

type UnapprovedReposResult struct {
	Candidates   []UnapprovedRepoCandidate
	MachineNames map[int64]string
}

// RecordRepositoryApprovalRefusal validates and persists a repository_not_approved
// refusal as the owner's request, in the inventory choices of `odea projects propose`.
func (s *Service) RecordRepositoryApprovalRefusal(
	ctx context.Context,
	in RepoApprovalRefusalInput,
) (RepoApprovalRefusalResult, error) {
	rawPath := strings.TrimSpace(in.RawPath)
	key := domain.CanonicalRepoPathKey(rawPath)
	if key == "" {
		return RepoApprovalRefusalResult{}, nil
	}
	tool := strings.TrimSpace(in.Tool)

	target, found, err := s.refusalTarget(ctx, in)
	if err != nil || !found {
		return RepoApprovalRefusalResult{}, err
	}
	blocked, err := s.repositoryRequestBlocked(ctx, target.MachineID, key, rawPath)
	if err != nil || blocked {
		return RepoApprovalRefusalResult{}, err
	}

	now := in.Now.UTC()
	upserted, err := s.stores.RepoProposals.UpsertProposedRepositoryChoice(ctx, target.MachineID, key, nil, now, domain.TruncateRunes(in.DecidedBy, 100))
	if err != nil {
		return RepoApprovalRefusalResult{MachineID: target.MachineID}, fmt.Errorf("record repository approval request: %w", err)
	}
	if !upserted.Updated {
		return RepoApprovalRefusalResult{}, nil
	}
	requestedAt := now
	if upserted.RequestedAt != nil {
		requestedAt = upserted.RequestedAt.UTC()
	}
	name := repoApprovalBaseName(key)
	if upserted.RequestedName != nil && strings.TrimSpace(*upserted.RequestedName) != "" {
		name = strings.TrimSpace(*upserted.RequestedName)
	}

	return RepoApprovalRefusalResult{
		Recorded:    true,
		MachineID:   target.MachineID,
		MachineName: target.MachineName,
		OwnerUserID: target.OwnerUserID,
		Key:         key,
		Path:        rawPath,
		Name:        name,
		Tool:        tool,
		RequestedAt: requestedAt,
	}, nil
}

func (s *Service) refusalTarget(ctx context.Context, refusal RepoApprovalRefusalInput) (machinesports.MachineOwnerTarget, bool, error) {
	lookupOwner := refusal.ActorUserID
	if lookupOwner <= 0 && refusal.ActorMachineID > 0 {
		oid, err := s.stores.RepoApprovals.GetMachineOwnerUserID(ctx, refusal.ActorMachineID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return machinesports.MachineOwnerTarget{}, false, err
		}
		if err == nil {
			lookupOwner = oid
		}
	}
	target, err := s.stores.RepoApprovals.FindActiveMachineForApproval(ctx, lookupOwner, strings.TrimSpace(refusal.MachineName), refusal.ActorMachineID)
	if errors.Is(err, domain.ErrNotFound) {
		return machinesports.MachineOwnerTarget{}, false, nil
	}
	if err != nil {
		return machinesports.MachineOwnerTarget{}, false, err
	}
	return target, target.MachineID > 0 && target.OwnerUserID > 0, nil
}

func (s *Service) repositoryRequestBlocked(ctx context.Context, machineID int64, key, rawPath string) (bool, error) {
	state, err := s.stores.RepoApprovals.GetRepositoryInventoryChoiceState(ctx, machineID, key)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return false, err
	}
	if err == nil {
		norm := strings.ToLower(strings.TrimSpace(state))
		if norm == "confirmed" || norm == "excluded" {
			return true, nil
		}
	}
	ignoredKeys, err := s.stores.RepoApprovals.ListIgnoredRepoKeysForMachine(ctx, machineID)
	if err != nil {
		return false, err
	}
	for _, k := range ignoredKeys {
		if k == rawPath || domain.SameRepoPath(k, key) {
			return true, nil
		}
	}
	return false, nil
}

// ListUnapprovedRepositories returns the repositories of active machines owned by
// ownerUserID that were asked for approval; a folder only declared by a scan is left out.
func (s *Service) ListUnapprovedRepositories(
	ctx context.Context,
	ownerUserID int64,
) (UnapprovedReposResult, error) {
	if ownerUserID <= 0 {
		return UnapprovedReposResult{}, nil
	}
	inventory, err := s.stores.RepoInventory.LoadRepoInventory(ctx, ownerUserID)
	if err != nil || len(inventory.Machines) == 0 {
		return UnapprovedReposResult{}, err
	}
	machines, choices, ignored, installs := inventory.Machines, inventory.Choices, inventory.Ignored, inventory.Installations

	machineNames := make(map[int64]string, len(machines))
	for _, m := range machines {
		if m.ID > 0 {
			machineNames[m.ID] = m.Name
		}
	}
	if len(machineNames) == 0 {
		return UnapprovedReposResult{}, nil
	}

	inv := classifyMachineInventoryChoices(choices)
	ignoredRepos := buildIgnoredReposMap(ignored)

	candidates := make(map[repoCandidateKey]*repoCandidateAcc)
	mergeInstallationRepoCandidates(candidates, machineNames, inv.toolState, installs)
	for _, dc := range inv.detectedChoices {
		overrideName := dc.requestedName != ""
		name := dc.requestedName
		if name == "" {
			name = repoApprovalBaseName(dc.key)
		}
		upsertRepoCandidate(candidates, machineNames, dc.machineID, dc.key, dc.key, name, "", dc.requestedAt, overrideName)
	}

	filtered := filterUnapprovedRepoCandidates(candidates, inv.repoState, inv.trustedRoots, ignoredRepos)
	requested := keepRequestedRepoCandidates(filtered)
	sortUnapprovedRepoCandidates(requested)

	return UnapprovedReposResult{
		Candidates:   toUnapprovedRepoCandidates(requested),
		MachineNames: machineNames,
	}, nil
}

type detectedRepoChoice struct {
	machineID     int64
	key           string
	requestedAt   *time.Time
	requestedName string
}

type trustedRootChoice struct {
	key       string
	decidedAt time.Time
}

type classifiedInventoryChoices struct {
	toolState       map[int64]map[string]string
	repoState       map[int64]map[string]string
	detectedChoices []detectedRepoChoice
	trustedRoots    map[int64][]trustedRootChoice
}

func classifyMachineInventoryChoices(rows []machinesports.RepoApprovalInventoryChoiceRow) classifiedInventoryChoices {
	out := classifiedInventoryChoices{
		toolState:    make(map[int64]map[string]string),
		repoState:    make(map[int64]map[string]string),
		trustedRoots: make(map[int64][]trustedRootChoice),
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
					out.trustedRoots[r.MachineID] = append(out.trustedRoots[r.MachineID], trustedRootChoice{key: ck, decidedAt: r.DecidedAt})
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
	candidates map[repoCandidateKey]*repoCandidateAcc,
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
	k := repoCandidateKey{MachineID: mid, Key: key}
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
	candidates map[repoCandidateKey]*repoCandidateAcc,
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
	candidates map[repoCandidateKey]*repoCandidateAcc,
	repoState map[int64]map[string]string,
	trustedRoots map[int64][]trustedRootChoice,
	ignoredRepos map[int64]map[string]bool,
) []*repoCandidateAcc {
	filtered := make([]*repoCandidateAcc, 0, len(candidates))
	for _, c := range candidates {
		if isRepoExcludedOrCovered(c, repoState, trustedRoots, ignoredRepos) {
			continue
		}
		filtered = append(filtered, c)
	}
	return filtered
}

func keepRequestedRepoCandidates(candidates []*repoCandidateAcc) []*repoCandidateAcc {
	requested := make([]*repoCandidateAcc, 0, len(candidates))
	for _, c := range candidates {
		if c.requestedAt != nil && !c.requestedAt.IsZero() {
			requested = append(requested, c)
		}
	}
	return requested
}

func isRepoIgnored(c *repoCandidateAcc, ignoredRepos map[int64]map[string]bool) bool {
	return ignoredRepos[c.machineID] != nil && (ignoredRepos[c.machineID][c.key] || ignoredRepos[c.machineID][c.path])
}

func isRepoExcludedOrCovered(
	c *repoCandidateAcc,
	repoState map[int64]map[string]string,
	trustedRoots map[int64][]trustedRootChoice,
	ignoredRepos map[int64]map[string]bool,
) bool {
	if st := repoState[c.machineID][c.key]; st == "confirmed" || st == "excluded" {
		return true
	}
	for _, root := range trustedRoots[c.machineID] {
		if domain.PathUnderRoot(c.key, root.key) && rootConfirmedAfterRequest(root, c) {
			return true
		}
	}
	return isRepoIgnored(c, ignoredRepos)
}

func rootConfirmedAfterRequest(root trustedRootChoice, c *repoCandidateAcc) bool {
	return c.requestedAt == nil || root.decidedAt.After(*c.requestedAt)
}

func sortUnapprovedRepoCandidates(requested []*repoCandidateAcc) {
	sort.Slice(requested, func(i, j int) bool {
		a, b := requested[i], requested[j]
		if !a.requestedAt.Equal(*b.requestedAt) {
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

func toUnapprovedRepoCandidates(requested []*repoCandidateAcc) []UnapprovedRepoCandidate {
	out := make([]UnapprovedRepoCandidate, 0, len(requested))
	for _, c := range requested {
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
			RequestedAt: *c.requestedAt,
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
