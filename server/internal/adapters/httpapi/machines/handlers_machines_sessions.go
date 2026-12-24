package machines

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

func (h *Handler) buildMachineOpenSessionsJSON(
	ctx context.Context,
	mr machinesports.OverviewMachineRow,
	now time.Time,
	sessions []machinesports.OverviewMachineSessionRow,
	instRes machineInstallationsResult,
	accountCaps map[int64][]byte,
) []machineSessionItemJSON {
	sOut := make([]machineSessionItemJSON, 0, len(sessions))
	if len(sessions) == 0 && !h.deps.HasOrchestration {
		return sOut
	}
	sids := make([]int64, 0, len(sessions))
	for _, sr := range sessions {
		sids = append(sids, sr.SessionID)
	}
	var presences map[int64]ports.SessionPresence
	if h.deps.HasOrchestration {
		presences = httpx.GetSessionPresences(ctx, h.deps.Ephemeral, sids)
	}
	for slotIdx, sr := range sessions {
		var presPtr *ports.SessionPresence
		if p, ok := presences[sr.SessionID]; ok {
			cp := p
			presPtr = &cp
		}
		sOut = append(sOut, buildMachineOpenSessionItem(mr, now, slotIdx, sr, presPtr, instRes, accountCaps))
	}
	return sOut
}

func buildMachineOpenSessionItem(
	mr machinesports.OverviewMachineRow,
	now time.Time,
	slotIdx int,
	sr machinesports.OverviewMachineSessionRow,
	presPtr *ports.SessionPresence,
	instRes machineInstallationsResult,
	accountCaps map[int64][]byte,
) machineSessionItemJSON {
	liveState := httpx.DeriveSessionLiveState(now, nil, sr.Deliverer, sr.HeartbeatAt, presPtr)
	var inTurn *bool
	var presVal, presNote *string
	var presAt *time.Time
	if presPtr != nil {
		inTurn = presPtr.InTurn
		if presPtr.Presence != "" {
			presVal = &presPtr.Presence
		}
		if presPtr.PresenceNote != "" {
			presNote = &presPtr.PresenceNote
		}
		presAt = presPtr.PresenceAt
	}
	hasDeliverer := sr.Deliverer != nil && *sr.Deliverer == "connector"
	wakeupReason := "no active push deliverer"
	if hasDeliverer {
		wakeupReason = "delivered by connector"
	}
	// What the session can do, from the declarations of its connector: its own,
	// its tool's on this machine, the machine's and its account's.
	toolKey := strings.ToLower(sr.AgentType)
	accID := httpx.DerefInt64Ptr(sr.ToolAccountID)
	if accID == 0 {
		accID = instRes.instAccountByTool[toolKey]
	}
	accCaps, hasAccount := accountCaps[accID]
	caps, declObj, sourceVal := httpx.BuildSessionEffectiveCapabilitiesFull(httpx.EffectiveCapabilitiesInput{
		SessionCaps:      sr.Capabilities,
		InstallationCaps: instRes.instCapsByTool[toolKey],
		MachineCaps:      mr.Capabilities,
		AccountCaps:      accCaps,
		HasAccount:       hasAccount,
		Deliverer:        sr.Deliverer,
	})
	var capsMap map[string]json.RawMessage
	if declObj != nil {
		// Its connector did speak: what is left unsaid is not its absence.
		capsMap = httpx.RewriteCapabilityReasonNotDeclared(caps)
	} else {
		capsMap = httpx.CapsToRawMap(caps)
	}
	return machineSessionItemJSON{
		SessionID:         sr.SessionID,
		Code:              sr.Code,
		Handle:            sr.Handle,
		AgentType:         sr.AgentType,
		WakeMode:          sr.WakeMode,
		Wakeup:            machineWakeupJSON{Mode: sr.WakeMode, Source: "declaration", Yes: hasDeliverer, Reason: wakeupReason},
		Waiting:           nil,
		VocabularyVersion: 2,
		Declaration:       declObj,
		Source:            sourceVal,
		Capabilities:      capsMap,
		Metrics: httpx.BuildSessionMetricsView(now, httpx.SessionMetricsInput{
			Model:          sr.Model,
			AgentType:      sr.AgentType,
			ContextUsed:    sr.ContextUsed,
			ContextMax:     sr.ContextMax,
			Nature:         sr.Nature,
			State:          sr.MetricState,
			Reason:         sr.MetricReason,
			MeasuredAt:     sr.MeasuredAt,
			MeasuredFor:    sr.MeasuredFor,
			InTurn:         inTurn,
			LastSeenAt:     &sr.LastSeenAt,
			DeclaredModels: httpx.LookupDeclaredModelsForSession(instRes.instModels, mr.ID, sr.AgentType),
		}),
		Role:          httpx.NullableStrPtr(sr.Role),
		Repo:          sr.Repo,
		Adapter:       sr.Adapter,
		ColorSlot:     slotIdx,
		ColorHex:      nil,
		Name:          sr.AgentName,
		Machine:       mr.Name,
		State:         domain.SessionState(liveState),
		Presence:      presVal,
		PresenceNote:  presNote,
		PresenceAt:    httpx.NullableTimeStr(presAt),
		StartedAt:     sr.StartedAt.UTC().Format(time.RFC3339Nano),
		LastSeenAt:    sr.LastSeenAt.UTC().Format(time.RFC3339Nano),
		ToolAccountID: sr.ToolAccountID,
		Provider:      httpx.NullableStrPtr(sr.AccountProvider),
		AccountLabel:  httpx.NullableStrPtr(sr.AccountLabel),
		Model:         sr.Model,
		Shell:         sr.Shell,
	}
}

func buildMachineCapabilitiesJSON(machDecl *apiv3.Capabilities) map[string]httpx.CapabilityEntryJSON {
	defaultCaps := map[string]httpx.CapabilityEntryJSON{
		"odea/host.fs.browse": {
			State:      domain.CapabilityAnswerNo,
			Kind:       domain.CapabilityEntryKind(apiv3.CapabilityUnavailable),
			ReasonCode: httpx.PtrOf(string(domain.NoticeNoConnectorHost)),
			Level:      domain.CapabilityLevelMachine,
		},
	}
	if machDecl == nil {
		return defaultCaps
	}
	mCaps := make(map[string]httpx.CapabilityEntryJSON)
	for cid, rawVal := range machDecl.Present {
		entry := httpx.BuildPresentCapabilityEntryFromRaw(cid, rawVal)
		entry.Level = "machine"
		mCaps[cid] = entry
	}
	for cid := range machDecl.Missing {
		if _, exists := mCaps[cid]; !exists {
			mCaps[cid] = httpx.DeclaredAbsentEntry(*machDecl, cid, "machine")
		}
	}
	if len(mCaps) > 0 {
		return mCaps
	}
	return defaultCaps
}

// applyMachineSessionsSpaceFilter places each session in its space and applies the context
// filter. It returns the parts that could not be read: an unreadable project index hides
// every session under a space filter.
func (h *Handler) applyMachineSessionsSpaceFilter(
	ctx context.Context,
	userID int64,
	contextMode string,
	machinesOut []machineOverviewJSON,
	allSessIDs []int64,
) []apiv3.UnreadPart {
	if allSessIDs == nil {
		allSessIDs = make([]int64, 0)
	}
	sessSpaces, unread := h.deps.LoadSessionSpaces(ctx, userID, allSessIDs)
	for i := range machinesOut {
		for j := range machinesOut[i].Sessions {
			sid := machinesOut[i].Sessions[j].SessionID
			setSessionItemSpaces(&machinesOut[i].Sessions[j], sessSpaces[sid])
		}
		// Space filter: sessions outside the selected space are absent.
		machinesOut[i].Sessions = keepContextSessions(machinesOut[i].Sessions, contextMode, sessSpaces)
	}
	return unread
}

func buildInventoryToolsJSON(
	machineID int64,
	inv apiv3.StoredInventory,
	instRes machineInstallationsResult,
	idx *machinesOverviewIndexes,
) ([]inventoryToolJSON, int) {
	invTools := make([]inventoryToolJSON, 0)
	confirmCount := 0
	for _, item := range inv.Tools {
		var tool apiv3.DeclaredTool
		if _, ok := apiv3.DecodeObject(item, &tool); !ok {
			continue
		}
		tName := strings.TrimSpace(tool.Tool)
		st := idx.chosenState(machineID, "tool", tName)
		if st == "detected" && tool.Installed && !instRes.absentTools[tName] {
			confirmCount++
		}
		invTools = append(invTools, inventoryToolJSON{
			Tool:          tName,
			State:         domain.ToolAccountState(st),
			Installed:     tool.Installed,
			Version:       tool.Version,
			SourceVersion: tool.SourceVersion,
			Family:        httpx.ToolFamilyName(tName),
			Level:         instRes.instLevelByTool[tName],
			Deprecated:    false,
		})
	}
	return invTools, confirmCount
}

func buildInventoryRootsJSON(
	machineID int64,
	inv apiv3.StoredInventory,
	idx *machinesOverviewIndexes,
) ([]inventoryRootJSON, int) {
	invRoots := make([]inventoryRootJSON, 0)
	confirmCount := 0
	for _, item := range inv.Roots {
		var root apiv3.DeclaredRoot
		if _, ok := apiv3.DecodeObject(item, &root); !ok {
			continue
		}
		rPath := strings.TrimSpace(root.Path)
		st := idx.chosenState(machineID, "root", rPath)
		if st == "detected" {
			confirmCount++
		}
		invRoots = append(invRoots, inventoryRootJSON{
			Path:     rPath,
			State:    domain.ToolAccountState(st),
			TrustNew: idx.chosenState(machineID, "trusted_root", rPath) == "confirmed",
		})
	}
	return invRoots, confirmCount
}

func buildInventoryAccountsJSON(inv apiv3.StoredInventory) []inventoryAccountJSON {
	invAccounts := make([]inventoryAccountJSON, 0)
	for _, item := range inv.AccountEntries() {
		var account apiv3.StoredAccount
		if _, ok := apiv3.DecodeObject(item, &account); !ok {
			continue
		}
		invAccounts = append(invAccounts, inventoryAccountJSON{
			Provider:         strings.TrimSpace(account.Provider),
			Label:            account.Label,
			State:            domain.ToolAccountState(httpx.NormalizeInventoryState(strings.TrimSpace(account.State))),
			StableIdentifier: account.StableIdentifier,
		})
	}
	return invAccounts
}
