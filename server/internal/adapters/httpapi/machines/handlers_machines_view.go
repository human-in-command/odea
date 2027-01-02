package machines

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type overviewRepoAccum struct {
	key       string
	path      string
	name      string
	tools     map[string]bool
	toApprove bool
}

type machineInstallationsResult struct {
	instsOut          []machineInstallationJSON
	instModels        map[httpx.MachineToolKey][]httpx.DeclaredModelWindow
	instLevelByTool   map[string]int
	instCapsByTool    map[string][]byte
	instAccountByTool map[string]int64
	absentTools       map[string]bool
	maxMeasuredAt     *time.Time
	reposByKey        map[string]*overviewRepoAccum
}

func (h *Handler) buildMachineOverviewJSON(
	ctx context.Context,
	actor domain.Actor,
	contextMode string,
	now time.Time,
	detail machinesapp.MachineOverviewDetail,
	idx *machinesOverviewIndexes,
	machIdx **domain.ProjectIndex,
	unread *machinesapp.UnreadParts,
) machineOverviewJSON {
	mr := detail.Machine
	machDecl := domain.ReadCapabilitiesObject(mr.Capabilities)
	roots := detail.ConfirmedRoots
	if roots == nil {
		roots = make([]string, 0)
	}

	instRes := buildMachineInstallationsAndRepos(mr.ID, detail.Installations, idx)
	// Access cut: the machine had a token and has none left, so it cannot call Odea until
	// reconnected.
	accessCut := detail.TokenActivity.AccessCut
	instRes.maxMeasuredAt = httpx.NewestTime(instRes.maxMeasuredAt, detail.TokenActivity.LastUsedAt)

	launchBlocked := launchScopeBlocked(detail.Unread) || launchScopeBlocked(unread.List())
	launchRules := idx.launchRules[mr.OwnerUserID]
	if launchBlocked {
		launchRules = nil
	}
	reposOut, reposToCheck, missingRepos := h.buildMachineRepositories(ctx, actor.UserID, mr.ID, contextMode, instRes.reposByKey, idx, machIdx, unread, launchRules)
	if launchScopeBlocked(unread.List()) {
		launchRules = nil
	}
	connectorObj, inventoryObj, toConfirmCount := buildMachineConnectorAndInventory(
		mr.ID, mr.Name, machDecl, accessCut, instRes.maxMeasuredAt, now, instRes, idx,
	)
	sOut := h.buildMachineOpenSessionsJSON(ctx, mr, now, detail.OpenSessions, instRes, idx.accountCaps)

	sysObj := httpx.CanonicalRawJSON(mr.System)
	capsObj := buildMachineCapabilitiesJSON(machDecl)

	machAccountIDs := idx.accountIDsByMachine[mr.Name]
	if machAccountIDs == nil {
		machAccountIDs = make([]int64, 0)
	}

	globalMCPs, mcpPolicy := buildMachineGlobalMCPs(machDecl, instRes.instsOut, idx.choicesByMachine[mr.ID]["global_mcp"])

	var newProjState *apiv3.MachineLaunchState
	var trustedFolders, countedFolders *int
	if inventoryObj != nil && !folderScopeBlocked(detail.Unread) && !folderScopeBlocked(unread.List()) {
		state, trusted, folders := domain.NewProjectsStateOf(inventoryObj.Roots)
		newProjState, trustedFolders, countedFolders = &state, &trusted, &folders
	}

	// Only the owner sets its inventory choices; the platform administrator also sees other
	// people's machines (`owner` names their owner).
	mine := mr.OwnerUserID == actor.UserID
	var launchState *apiv3.MachineLaunchState
	var launchable, counted *int
	if launchRules != nil {
		state, launchableCount, countedCount := domain.AggregateMachineLaunch(projectLaunchStates(reposOut))
		launchState, launchable, counted = &state, &launchableCount, &countedCount
	}
	out := machineOverviewJSON{
		ID:                  mr.ID,
		Machine:             mr.Name,
		Mine:                mine,
		Kind:                domain.MachineKind(mr.Kind),
		System:              sysObj,
		Connector:           connectorObj,
		AccessCut:           accessCut,
		Capabilities:        capsObj,
		Roots:               roots,
		Inventory:           inventoryObj,
		Installations:       instRes.instsOut,
		Sessions:            sOut,
		Repositories:        reposOut,
		MissingRepositories: missingRepos,
		RepositoriesToCheck: reposToCheck,
		ToConfirm:           toConfirmCount,
		ToolAccounts:        machAccountIDs,
		GlobalMCPs:          globalMCPs,
		GlobalMCPPolicy:     &mcpPolicy,
		LaunchState:         launchState,
		LaunchableProjects:  launchable,
		CountedProjects:     counted,
		NewProjectsState:    newProjState,
		TrustedFolders:      trustedFolders,
		CountedFolders:      countedFolders,
		Unread:              detail.Unread,
	}
	if mine {
		out.Scopes = declaredScopes(machDecl)
		out.Linger = declaredLinger(machDecl)
	}
	if !mine {
		owner := mr.OwnerLogin
		out.Owner = &owner
	} else if actor.Kind == domain.ActorOperator {
		launches := mr.LaunchesElsewhere
		out.LaunchesElsewhere = &launches
	}
	return out
}

func declaredScopes(machDecl *apiv3.Capabilities) *apiv3.MachineScopes {
	if machDecl == nil {
		return nil
	}
	return machDecl.Scopes
}

func declaredLinger(machDecl *apiv3.Capabilities) apiv3.LingerState {
	if machDecl == nil {
		return ""
	}
	return domain.NormalizeLingerState(machDecl.Linger)
}

func buildMachineInstallationsAndRepos(
	machineID int64,
	installations []machinesports.OverviewInstallationRow,
	idx *machinesOverviewIndexes,
) machineInstallationsResult {
	res := machineInstallationsResult{
		instsOut:          make([]machineInstallationJSON, 0),
		instModels:        make(map[httpx.MachineToolKey][]httpx.DeclaredModelWindow),
		instLevelByTool:   make(map[string]int),
		instCapsByTool:    make(map[string][]byte),
		instAccountByTool: make(map[string]int64),
		absentTools:       make(map[string]bool),
		reposByKey:        make(map[string]*overviewRepoAccum),
	}
	for _, inst := range installations {
		res.maxMeasuredAt = httpx.NewestTime(res.maxMeasuredAt, inst.MeasuredAt)
		res.instCapsByTool[strings.ToLower(inst.Tool)] = inst.Capabilities
		if inst.ToolAccountID != nil {
			res.instAccountByTool[strings.ToLower(inst.Tool)] = *inst.ToolAccountID
		}
		var declMap map[string]json.RawMessage
		if len(inst.Capabilities) > 0 {
			_ = json.Unmarshal(inst.Capabilities, &declMap)
			if dm := httpx.ParseInstallationModelsFromCaps(inst.Capabilities); len(dm) > 0 {
				res.instModels[httpx.MachineToolKey{MachineID: machineID, Tool: strings.ToLower(inst.Tool)}] = dm
			}
		}
		instState := idx.chosenState(machineID, "tool", inst.Tool)
		decl := domain.ReadCapabilitiesObject(inst.Capabilities)
		isAbsent := decl != nil && strings.TrimSpace(string(decl.State)) == "absent"
		if isAbsent {
			res.absentTools[inst.Tool] = true
			if instState != "removed" {
				instState = "absent"
			}
		}
		var installedPtr *bool
		if isAbsent {
			f := false
			installedPtr = &f
		}
		lvl, instCapsOut := collectInstallationDecl(inst.Tool, instState, decl, res.reposByKey)
		res.instLevelByTool[inst.Tool] = lvl
		var modelDescs map[string]modelDescriptionJSON
		if decl != nil {
			models, descs := NormalizeInstallationDeclarationModels(decl.Models, inst.Tool)
			modelDescs = descs
			if models != nil {
				declMap["models"] = models
			}
		} else {
			modelDescs = map[string]modelDescriptionJSON{}
		}
		decidedBy, decidedAt := idx.toolDecision(machineID, inst.Tool)
		available, availableCompat := newerAvailableVersion(inst)
		installedMajors, selectedMajor, selectedMajorBy, selectedMajorAt := buildInstalledMajorsView(inst)
		res.instsOut = append(res.instsOut, machineInstallationJSON{
			ID:                 inst.ID,
			Tool:               inst.Tool,
			Version:            inst.Version,
			State:              domain.ToolAccountState(instState),
			Installed:          installedPtr,
			ToolAccountID:      inst.ToolAccountID,
			CredentialMissing:  instState != "absent" && instState != "removed" && domain.InstallationMissingCredential(domain.Installation{Tool: inst.Tool, ToolAccountID: inst.ToolAccountID, Capabilities: inst.Capabilities}),
			Capabilities:       instCapsOut,
			Declaration:        declMap,
			AgoraModel:         nil,
			ModelDescriptions:  modelDescs,
			MeasuredAt:         httpx.NullableTimeStr(inst.MeasuredAt),
			TestedMinVersion:   inst.TestedMinVersion,
			TestedMaxVersion:   inst.TestedMaxVersion,
			CompatStatus:       inst.CompatStatus,
			VersionMajor:       inst.VersionMajor,
			UntestedMajor:      inst.UntestedMajor,
			MajorConfirmedBy:   inst.MajorConfirmedBy,
			MajorConfirmedAt:   httpx.NullableTimeStr(inst.MajorConfirmedAt),
			InstalledMajors:    installedMajors,
			SelectedMajor:      selectedMajor,
			SelectedMajorBy:    selectedMajorBy,
			SelectedMajorAt:    selectedMajorAt,
			AvailableVersion:   available,
			AvailableCompat:    availableCompat,
			Update:             toolUpdateView(inst),
			AvailableCheckedAt: httpx.NullableTimeStr(inst.AvailableCheckedAt),
			Family:             httpx.ToolFamilyName(inst.Tool),
			Level:              lvl,
			Deprecated:         false,
			MCP:                installationMCPFromDecl(decl),
			LaunchConsent:      domain.InstallationLaunchConsent(domain.Installation{LaunchConsent: inst.LaunchConsent, Capabilities: inst.Capabilities}),
			DecidedBy:          decidedBy,
			DecidedAt:          decidedAt,
		})
	}
	if mc := idx.choicesByMachine[machineID]; mc != nil {
		for key, st := range mc["repository"] {
			reqName := idx.repoRequestedName(machineID, key)
			if acc, exists := res.reposByKey[key]; !exists {
				name := httpx.RepoBaseName(key)
				if reqName != "" {
					name = reqName
				}
				res.reposByKey[key] = &overviewRepoAccum{
					key:   key,
					path:  key,
					name:  name,
					tools: make(map[string]bool),
				}
			} else if st == "detected" && reqName != "" {
				acc.name = reqName
			}
		}
	}
	return res
}

func newerAvailableVersion(inst machinesports.OverviewInstallationRow) (*string, apiv3.CompatStatus) {
	if inst.AvailableVersion == nil || inst.Version == nil || !apiv3.NewerToolVersion(*inst.AvailableVersion, *inst.Version) {
		return nil, ""
	}
	var testedMin, testedMax string
	if inst.TestedMinVersion != nil {
		testedMin = *inst.TestedMinVersion
	}
	if inst.TestedMaxVersion != nil {
		testedMax = *inst.TestedMaxVersion
	}
	return inst.AvailableVersion, apiv3.CompatStatus(domain.EvaluateCompatStatus(*inst.AvailableVersion, testedMin, testedMax))
}

func collectInstallationDecl(
	tool, instState string,
	decl *apiv3.Capabilities,
	reposByKey map[string]*overviewRepoAccum,
) (int, map[string]httpx.CapabilityEntryJSON) {
	lvl := 0
	instCapsOut := make(map[string]httpx.CapabilityEntryJSON)
	if decl == nil {
		return lvl, instCapsOut
	}
	for cid, rawVal := range decl.Present {
		instCapsOut[cid] = httpx.BuildPresentCapabilityEntryFromRaw(cid, rawVal)
		switch cid {
		case "odea/host.session.spawn":
			lvl += 4
		case "odea/session.terminate":
			lvl += 2
		}
	}
	for cid := range decl.Missing {
		if _, exists := instCapsOut[cid]; !exists {
			instCapsOut[cid] = httpx.DeclaredAbsentEntry(*decl, cid, httpx.CapabilityLevel(cid))
		}
	}
	if instState != "excluded" && instState != "absent" && instState != "removed" {
		collectInstallationRepos(tool, *decl, reposByKey)
	}
	return lvl, instCapsOut
}

func collectInstallationRepos(tool string, decl apiv3.Capabilities, reposByKey map[string]*overviewRepoAccum) {
	entries := decl.RepositoriesDetail
	if entries == nil {
		entries = decl.Repositories
	}
	for _, item := range entries {
		// An entry written as a bare text is not listed here: its path is empty.
		repo, _ := apiv3.DecodeStoredRepository(item)
		rawPath := strings.TrimSpace(repo.Path)
		key := domain.RepoPathKey(rawPath)
		if key == "" {
			continue
		}
		acc := reposByKey[key]
		if acc == nil {
			rName := strings.TrimSpace(repo.Name)
			if rName == "" {
				rName = httpx.RepoBaseName(key)
			}
			acc = &overviewRepoAccum{
				key:   key,
				path:  rawPath,
				name:  rName,
				tools: make(map[string]bool),
			}
			reposByKey[key] = acc
		}
		acc.tools[tool] = true
		acc.toApprove = acc.toApprove || repo.ToApprove
	}
}

func (h *Handler) buildMachineRepositories(
	ctx context.Context,
	userID, machineID int64,
	contextMode string,
	reposByKey map[string]*overviewRepoAccum,
	idx *machinesOverviewIndexes,
	machIdx **domain.ProjectIndex,
	unread *machinesapp.UnreadParts,
	rules *domain.OwnerLaunchRules,
) ([]machineRepositoryJSON, int, int) {
	repoKeys := make([]string, 0, len(reposByKey))
	for k := range reposByKey {
		repoKeys = append(repoKeys, k)
	}
	sort.Strings(repoKeys)

	trustedRootsMap := map[string]string{}
	if mc := idx.choicesByMachine[machineID]; mc != nil && mc["trusted_root"] != nil {
		trustedRootsMap = mc["trusted_root"]
	}

	choices := inventoryChoicesOf(machineID, idx.choicesByMachine[machineID])
	reposOut := make([]machineRepositoryJSON, 0, len(repoKeys))
	launchOK := rules != nil
	var prepared []domain.DeclaredRepo
	var availableInsts []domain.Installation
	if launchOK {
		prepared = domain.PrepareDeclarations(rules.Installations[machineID])
		availableInsts = rules.Available[machineID]
	}
	reposToCheck := 0
	missingRepos := 0
	for _, key := range repoKeys {
		acc := reposByKey[key]
		// A repository of the other context's project is absent and counts nowhere.
		if !h.isMachineRepoVisibleInContext(ctx, userID, machineID, contextMode, acc, machIdx, unread) {
			continue
		}
		tList := sortedMapKeys(acc.tools)
		st := idx.chosenState(machineID, "repository", key)
		hasExplicitDetected := idx.hasExplicitDetectedRepoChoice(machineID, key)
		underRoot := findTrustedRootForRepo(key, trustedRootsMap)
		declared := len(tList) > 0
		checked := st == "confirmed" || (!hasExplicitDetected && st != "excluded" && underRoot != nil)
		if declared {
			checked = domain.RepositoryLaunchApproved(acc.toApprove, key, choices)
		}
		ignored := idx.ignoredByMachine[machineID][key]
		missing := st == "confirmed" && !declared
		if (declared || hasExplicitDetected) && !checked && !ignored {
			reposToCheck++
		}
		if missing {
			missingRepos++
		}
		var launch *apiv3.ProjectLaunchState
		if declared && !ignored && !missing && launchOK {
			marks := domain.LaunchProjectMarksOf(rules.Marks, machineID, acc.name, acc.path, prepared)
			state := domain.MachineProjectLaunchState(acc.name, acc.path, key, acc.toApprove, choices, prepared, availableInsts, marks, rules.Accounts)
			launch = &state
		}
		reposOut = append(reposOut, machineRepositoryJSON{
			Key:         key,
			Path:        acc.path,
			Name:        acc.name,
			Tools:       tList,
			State:       domain.ToolAccountState(st),
			Checked:     checked,
			LaunchState: launch,
			UnderRoot:   underRoot,
			Declared:    declared,
			Ignored:     ignored,
			Missing:     missing,
		})
	}
	return reposOut, reposToCheck, missingRepos
}

func projectLaunchStates(repos []machineRepositoryJSON) []apiv3.ProjectLaunchState {
	states := make([]apiv3.ProjectLaunchState, 0, len(repos))
	for _, repo := range repos {
		if repo.LaunchState != nil {
			states = append(states, *repo.LaunchState)
		}
	}
	return states
}

func (h *Handler) isMachineRepoVisibleInContext(
	ctx context.Context,
	userID, machineID int64,
	contextMode string,
	acc *overviewRepoAccum,
	machIdx **domain.ProjectIndex,
	unread *machinesapp.UnreadParts,
) bool {
	if contextMode == domain.SpaceKeyAll {
		return true
	}
	if *machIdx == nil {
		idx, err := h.deps.LoadProjectIndex(ctx, userID)
		if !unread.Read(ctx, apiv3.UnreadPartProjectIndex, err) {
			return false
		}
		*machIdx = idx
	}
	var set domain.SpaceSet
	if p, ok := (*machIdx).Resolve(domain.SessionProjectInput{
		CWD: acc.path, AgentRepo: acc.name, MachineID: machineID,
	}); ok {
		set = domain.SpaceSet{
			Keys:      domain.UnionSpaceKeys([][]string{p.Spaces}),
			AllSpaces: p.AllSpaces,
		}
	}
	return domain.SpaceSetVisible(set, contextMode)
}

func inventoryChoicesOf(machineID int64, choicesByKind map[string]map[string]string) []domain.InventoryChoice {
	var choices []domain.InventoryChoice
	for kind, byKey := range choicesByKind {
		for key, state := range byKey {
			choices = append(choices, domain.InventoryChoice{MachineID: machineID, Kind: kind, Key: key, State: state})
		}
	}
	return choices
}

func findTrustedRootForRepo(key string, trustedRootsMap map[string]string) *string {
	for rk, rv := range trustedRootsMap {
		if rv == "confirmed" && domain.UnderRootPath(key, rk) {
			root := rk
			return &root
		}
	}
	return nil
}

func sortedMapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func buildMachineConnectorAndInventory(
	machineID int64,
	machineName string,
	machDecl *apiv3.Capabilities,
	accessCut bool,
	maxMeasuredAt *time.Time,
	now time.Time,
	instRes machineInstallationsResult,
	idx *machinesOverviewIndexes,
) (*machineConnectorJSON, *machineInventoryJSON, int) {
	toConfirmCount := idx.detectedAccountsByMachine[machineName]
	if machDecl == nil {
		return nil, nil, toConfirmCount
	}

	var co apiv3.DeclaredConnector
	if machDecl.Connector != nil {
		co = *machDecl.Connector
	}
	alive := !accessCut && httpx.ConnectorAlive(maxMeasuredAt, now)
	connectorObj := &machineConnectorJSON{
		Version:     strings.TrimSpace(co.Version),
		Fingerprint: strings.TrimSpace(co.Fingerprint),
		Contract:    machDecl.Contract,
		DeclaredAt:  machDecl.DeclaredAt,
		SeenAt:      httpx.NullableTimeStr(maxMeasuredAt),
		Alive:       alive,
	}

	var inventoryObj *machineInventoryJSON
	if inv := machDecl.Inventory; inv != nil {
		invTools, toolConfirm := buildInventoryToolsJSON(machineID, *inv, instRes, idx)
		invRoots, rootConfirm := buildInventoryRootsJSON(machineID, *inv, idx)
		invAccounts := buildInventoryAccountsJSON(*inv)
		toConfirmCount += toolConfirm + rootConfirm
		inventoryObj = &machineInventoryJSON{
			Tools:        invTools,
			Roots:        invRoots,
			ToolAccounts: invAccounts,
		}
	}
	return connectorObj, inventoryObj, toConfirmCount
}

func installationMCPFromDecl(decl *apiv3.Capabilities) *apiv3.InstallationMCP {
	if decl == nil || decl.MCP == nil {
		return nil
	}
	var mcp apiv3.InstallationMCP
	if json.Unmarshal(decl.MCP, &mcp) != nil {
		return nil
	}
	return mcp.Normalized()
}

func buildMachineGlobalMCPs(
	machDecl *apiv3.Capabilities,
	insts []machineInstallationJSON,
	choices map[string]string,
) ([]apiv3.MachineGlobalMCP, apiv3.MachineGlobalMCPPolicy) {
	detectedByTool := make(map[string][]string)
	for _, inst := range insts {
		if inst.State == "absent" || inst.State == "removed" || inst.MCP == nil || inst.MCP.GlobalScope != apiv3.GlobalMCPAuditable {
			continue
		}
		if len(inst.MCP.DetectedGlobalMCPs) > 0 {
			detectedByTool[inst.Tool] = inst.MCP.DetectedGlobalMCPs
		}
	}
	var localAllowed *[]string
	if machDecl != nil {
		localAllowed = machDecl.LocalAllowedGlobalMCPs
	}
	return domain.BuildMachineGlobalMCPView(detectedByTool, choices, localAllowed)
}

// Shows the owner what became of their consents; a failed read leaves them out, the state still
// shows.
func (h *Handler) applyLaunchConsentRequests(ctx context.Context, actor domain.Actor, machines []machineOverviewJSON) {
	if h.deps.LoadLaunchConsentRequests == nil || actor.Kind != domain.ActorOperator {
		return
	}
	requests, err := h.deps.LoadLaunchConsentRequests(ctx, actor.UserID)
	if err != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.WarnContext(ctx, "launch consent requests could not be read", "error", err)
		}
		return
	}
	for i := range machines {
		for j := range machines[i].Installations {
			machines[i].Installations[j].ConsentRequest = requests[machines[i].Installations[j].ID]
		}
	}
}

func toolUpdateView(row machinesports.OverviewInstallationRow) *apiv3.ToolUpdateProgress {
	if row.UpdateActionID == nil {
		return nil
	}
	return &apiv3.ToolUpdateProgress{ActionID: *row.UpdateActionID, State: apiv3.ActionState(row.UpdateState), Cause: apiv3.ToolUpdateFailure(row.UpdateCause), VersionAfter: row.UpdateVersionAfter}
}
