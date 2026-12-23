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
	key   string
	path  string
	name  string
	tools map[string]bool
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
) machineOverviewJSON {
	mr := detail.Machine
	var machDecl map[string]json.RawMessage
	if len(mr.Capabilities) > 0 {
		_ = json.Unmarshal(mr.Capabilities, &machDecl)
	}
	roots := detail.ConfirmedRoots
	if roots == nil {
		roots = make([]string, 0)
	}

	instRes := buildMachineInstallationsAndRepos(mr.ID, detail.Installations, idx)
	// Access cut: the machine had a token and has none left, so it cannot call
	// Odea until someone reconnects it.
	accessCut := detail.TokenActivity.AccessCut
	instRes.maxMeasuredAt = httpx.NewestTime(instRes.maxMeasuredAt, detail.TokenActivity.LastUsedAt)

	reposOut, reposToCheck, missingRepos := h.buildMachineRepositories(ctx, actor.UserID, mr.ID, contextMode, instRes.reposByKey, idx, machIdx)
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

	// `mine`: the caller owns the machine, so its inventory choices are theirs to
	// make (POST /api/v3/ui/machines/choices only accepts the owner). The platform
	// administrator also sees other people's machines: `owner` names their owner.
	mine := mr.OwnerUserID == actor.UserID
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
		Unread:              detail.Unread,
	}
	if mine {
		out.Scopes = declaredScopes(machDecl)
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

// declaredScopes: the ownerless scopes of the machine's last declaration; nil
// when its connector does not declare them.
func declaredScopes(machDecl map[string]json.RawMessage) *apiv3.MachineScopes {
	var scopes *apiv3.MachineScopes
	if err := json.Unmarshal(machDecl["scopes"], &scopes); err != nil {
		return nil
	}
	return scopes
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
		if declMap != nil {
			if rawSt := httpx.StringFromRawMap(declMap, "state"); rawSt == "absent" {
				instState = "absent"
				res.absentTools[inst.Tool] = true
			}
		}
		lvl, instCapsOut := collectInstallationDecl(inst.Tool, instState, declMap, res.reposByKey)
		res.instLevelByTool[inst.Tool] = lvl
		modelDescs := NormalizeInstallationDeclarationModels(declMap, inst.Tool)
		res.instsOut = append(res.instsOut, machineInstallationJSON{
			ID:                inst.ID,
			Tool:              inst.Tool,
			Version:           inst.Version,
			State:             domain.ToolAccountState(instState),
			ToolAccountID:     inst.ToolAccountID,
			CredentialMissing: instState != "absent" && domain.InstallationMissingCredential(domain.Installation{Tool: inst.Tool, ToolAccountID: inst.ToolAccountID, Capabilities: inst.Capabilities}),
			Capabilities:      instCapsOut,
			Declaration:       declMap,
			AgoraModel:        nil,
			ModelDescriptions: modelDescs,
			MeasuredAt:        httpx.NullableTimeStr(inst.MeasuredAt),
			TestedMinVersion:  inst.TestedMinVersion,
			TestedMaxVersion:  inst.TestedMaxVersion,
			CompatStatus:      inst.CompatStatus,
			Family:            httpx.ToolFamilyName(inst.Tool),
			Level:             lvl,
			Deprecated:        false,
			MCP:               installationMCPFromDecl(declMap),
			LaunchConsent:     domain.ReadCapabilities(inst.Capabilities).LaunchConsent,
		})
	}
	// Include repositories present in inventory_choices even if not currently declared.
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

func collectInstallationDecl(
	tool, instState string,
	declMap map[string]json.RawMessage,
	reposByKey map[string]*overviewRepoAccum,
) (int, map[string]httpx.CapabilityEntryJSON) {
	// Compute level (spawn=4, terminate=2) and collect declared repositories.
	lvl := 0
	instCapsOut := make(map[string]httpx.CapabilityEntryJSON)
	if declMap == nil {
		return lvl, instCapsOut
	}
	pres := httpx.RawSubMap(declMap, "present")
	abs := httpx.RawSubMap(declMap, "missing")
	missingKinds := httpx.RawSubMap(declMap, "missing_kinds")
	missingCodes := httpx.RawSubMap(declMap, "missing_codes")
	for cid, rawVal := range pres {
		instCapsOut[cid] = httpx.BuildPresentCapabilityEntryFromRaw(cid, rawVal)
		switch cid {
		case "odea/host.session.spawn":
			lvl += 4
		case "odea/session.terminate":
			lvl += 2
		}
	}
	for cid, whyRaw := range abs {
		if _, exists := instCapsOut[cid]; !exists {
			var reason string
			_ = json.Unmarshal(whyRaw, &reason)
			kind := httpx.ResolveMissingCapabilityKindFromRaw(cid, reason, missingKinds, missingCodes)
			instCapsOut[cid] = httpx.MissingCapabilityEntry(string(kind), whyRaw, httpx.CapabilityLevel(cid))
		}
	}
	if instState != "excluded" && instState != "absent" {
		collectInstallationRepos(tool, declMap, reposByKey)
	}
	return lvl, instCapsOut
}

func collectInstallationRepos(tool string, declMap map[string]json.RawMessage, reposByKey map[string]*overviewRepoAccum) {
	rawDeps := firstInstallationRepoList(declMap)
	for _, item := range rawDeps {
		var dm map[string]json.RawMessage
		if json.Unmarshal(item, &dm) != nil || dm == nil {
			continue
		}
		rawPath := httpx.StringFromRawMap(dm, "path")
		key := domain.RepoPathKey(rawPath)
		if key == "" {
			continue
		}
		acc := reposByKey[key]
		if acc == nil {
			rName := httpx.StringFromRawMap(dm, "name")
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
	}
}

func firstInstallationRepoList(declMap map[string]json.RawMessage) []json.RawMessage {
	for _, key := range []string{"repositories_detail", "repositories"} {
		if list, ok := httpx.RawMessageList(declMap, key); ok {
			return list
		}
	}
	return nil
}

func (h *Handler) buildMachineRepositories(
	ctx context.Context,
	userID, machineID int64,
	contextMode string,
	reposByKey map[string]*overviewRepoAccum,
	idx *machinesOverviewIndexes,
	machIdx **domain.ProjectIndex,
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

	reposOut := make([]machineRepositoryJSON, 0, len(repoKeys))
	reposToCheck := 0
	missingRepos := 0
	for _, key := range repoKeys {
		acc := reposByKey[key]
		// The Work / Personal filter: a repository of the other context's project is
		// absent, and counts nowhere (to check, missing).
		if !h.isMachineRepoVisibleInContext(ctx, userID, machineID, contextMode, acc, machIdx) {
			continue
		}
		tList := sortedMapKeys(acc.tools)
		st := idx.chosenState(machineID, "repository", key)
		hasExplicitDetected := idx.hasExplicitDetectedRepoChoice(machineID, key)
		underRoot := findTrustedRootForRepo(key, trustedRootsMap)
		checked := st == "confirmed" || (!hasExplicitDetected && st != "excluded" && underRoot != nil)
		declared := len(tList) > 0
		ignored := idx.ignoredByMachine[machineID][key]
		missing := st == "confirmed" && !declared
		if (declared || hasExplicitDetected) && !checked && !ignored {
			reposToCheck++
		}
		if missing {
			missingRepos++
		}
		reposOut = append(reposOut, machineRepositoryJSON{
			Key:       key,
			Path:      acc.path,
			Name:      acc.name,
			Tools:     tList,
			State:     domain.ToolAccountState(st),
			Checked:   checked,
			UnderRoot: underRoot,
			Declared:  declared,
			Ignored:   ignored,
			Missing:   missing,
		})
	}
	return reposOut, reposToCheck, missingRepos
}

func (h *Handler) isMachineRepoVisibleInContext(
	ctx context.Context,
	userID, machineID int64,
	contextMode string,
	acc *overviewRepoAccum,
	machIdx **domain.ProjectIndex,
) bool {
	if contextMode == domain.SpaceKeyAll {
		return true
	}
	if *machIdx == nil {
		*machIdx = h.deps.LoadProjectIndex(ctx, userID)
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
	machDecl map[string]json.RawMessage,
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

	co := httpx.RawSubMap(machDecl, "connector")
	alive := !accessCut && httpx.ConnectorAlive(maxMeasuredAt, now)
	contractRaw := machDecl["contract"]
	declaredAtRaw := machDecl["declared_at"]
	connectorObj := &machineConnectorJSON{
		Version:     httpx.StringFromRawMap(co, "version"),
		Fingerprint: httpx.StringFromRawMap(co, "fingerprint"),
		Contract:    contractRaw,
		DeclaredAt:  httpx.DecodeJSONStringPtr(declaredAtRaw),
		SeenAt:      httpx.NullableTimeStr(maxMeasuredAt),
		Alive:       alive,
	}

	var inventoryObj *machineInventoryJSON
	invRaw := httpx.RawSubMap(machDecl, "inventory")
	if invRaw != nil {
		invTools, toolConfirm := buildInventoryToolsJSON(machineID, invRaw, instRes, idx)
		invRoots, rootConfirm := buildInventoryRootsJSON(machineID, invRaw, idx)
		invAccounts := buildInventoryAccountsJSON(invRaw)
		toConfirmCount += toolConfirm + rootConfirm
		inventoryObj = &machineInventoryJSON{
			Tools:        invTools,
			Roots:        invRoots,
			ToolAccounts: invAccounts,
		}
	}
	return connectorObj, inventoryObj, toConfirmCount
}

// installationMCPFromDecl reads the `mcp` declaration of an installation, nil
// when absent or outside the closed lists.
func installationMCPFromDecl(declMap map[string]json.RawMessage) *apiv3.InstallationMCP {
	raw, ok := declMap["mcp"]
	if !ok {
		return nil
	}
	var mcp apiv3.InstallationMCP
	if json.Unmarshal(raw, &mcp) != nil {
		return nil
	}
	return mcp.Normalized()
}

func buildMachineGlobalMCPs(
	machDecl map[string]json.RawMessage,
	insts []machineInstallationJSON,
	choices map[string]string,
) ([]apiv3.MachineGlobalMCP, apiv3.MachineGlobalMCPPolicy) {
	detectedByTool := make(map[string][]string)
	for _, inst := range insts {
		if inst.State == "absent" || inst.MCP == nil || inst.MCP.GlobalScope != apiv3.GlobalMCPAuditable {
			continue
		}
		if len(inst.MCP.DetectedGlobalMCPs) > 0 {
			detectedByTool[inst.Tool] = inst.MCP.DetectedGlobalMCPs
		}
	}
	var localAllowed *[]string
	if rawLocal, ok := machDecl["local_allowed_global_mcps"]; ok && string(rawLocal) != "null" {
		var list []string
		if json.Unmarshal(rawLocal, &list) == nil {
			localAllowed = &list
		}
	}
	return domain.BuildMachineGlobalMCPView(detectedByTool, choices, localAllowed)
}

// applyLaunchConsentRequests shows the owner, signed in, what became of the
// consents they gave. A failed read leaves them out: the state itself still shows.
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
