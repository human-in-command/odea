package session

import (
	"context"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type UISessionsActionRef struct {
	ID          int64
	State       string
	RequestedAt time.Time
	Level       string
}

type UISessionsTakeoverRef struct {
	ID   int64
	Code string
	Name string
}

type UISessionsSnapshot struct {
	Sessions              []sessionports.UISessionListRow
	SessionIDs            []int64
	MachineIDs            []int64
	Installations         []sessionports.UIInstallationRow
	PartsByAgent          map[int64][]sessionports.AgentThreadParticipationRow
	LastMsgBySession      map[int64]time.Time
	CompactionBySess      map[int64]UISessionsActionRef
	RequestedEndBySess    map[int64]UISessionsActionRef
	RequestedEffortBySess map[int64]UISessionsActionRef
	TakeoverOfBySess      map[int64]UISessionsTakeoverRef
	Takeovers             []domain.SessionTakeover
	Shades                map[string]int
	SpawnedByAgora        map[int64]bool
	RequestedLevels       map[int64]string
	StructureOrigins      map[int64]*apiv3.StructureOrigin
	Unread                []apiv3.UnreadPart
}

func (s *Service) GetUISessionsSnapshot(ctx context.Context, ownerUserID int64) (UISessionsSnapshot, error) {
	rows, err := s.stores.UIList.ListUISessions(ctx, ownerUserID)
	if err != nil {
		return UISessionsSnapshot{}, err
	}
	snap := UISessionsSnapshot{
		Sessions:              rows,
		PartsByAgent:          make(map[int64][]sessionports.AgentThreadParticipationRow),
		LastMsgBySession:      make(map[int64]time.Time),
		CompactionBySess:      make(map[int64]UISessionsActionRef),
		RequestedEndBySess:    make(map[int64]UISessionsActionRef),
		RequestedEffortBySess: make(map[int64]UISessionsActionRef),
		TakeoverOfBySess:      make(map[int64]UISessionsTakeoverRef),
		SpawnedByAgora:        make(map[int64]bool),
		RequestedLevels:       make(map[int64]string),
		StructureOrigins:      make(map[int64]*apiv3.StructureOrigin),
	}
	if len(rows) == 0 {
		return snap, nil
	}

	sessionIDs, machineIDs, agentIDs, legacySpawnIDs := collectUISessionsIDs(rows)
	snap.SessionIDs = sessionIDs
	snap.MachineIDs = machineIDs
	applyUISessionGoldenSpawns(&snap)

	unread := shared.NewUnreadParts(nil)
	if len(agentIDs) > 0 {
		if parts, err := s.stores.UIList.ListAgentThreadParticipations(ctx, agentIDs); unread.Read(ctx, apiv3.UnreadPartSessionThreads, err) {
			for _, pr := range parts {
				snap.PartsByAgent[pr.AgentID] = append(snap.PartsByAgent[pr.AgentID], pr)
			}
		}
	}
	if lastMsgs, err := s.stores.UIList.ListUISessionLastMessages(ctx, sessionIDs); unread.Read(ctx, apiv3.UnreadPartLastMessages, err) && lastMsgs != nil {
		snap.LastMsgBySession = lastMsgs
	}
	if actions, err := s.stores.UIList.ListUISessionActions(ctx, sessionIDs, legacySpawnIDs); unread.Read(ctx, apiv3.UnreadPartSessionActions, err) {
		applyUISessionActions(&snap, actions, legacySpawnIDs)
	}
	if takeovers, err := s.stores.Takeovers.ListSessionTakeoverSources(ctx, ownerUserID, sessionIDs); unread.Read(ctx, apiv3.UnreadPartTakeovers, err) {
		applySessionTakeovers(&snap, takeovers)
	}
	if s.stores.Shades != nil {
		if shades, err := s.stores.Shades.ListSessionShades(ctx, ownerUserID, sessionIDs); unread.Read(ctx, apiv3.UnreadPartTakeovers, err) {
			snap.Shades = shades
		}
	}
	if installs, err := s.stores.UIList.ListUIInstallations(ctx, machineIDs); unread.Read(ctx, apiv3.UnreadPartInstallations, err) {
		applyUIInstallations(&snap, installs)
	}
	if s.launchOrigins != nil && len(sessionIDs) > 0 {
		if origins, err := s.launchOrigins.ListSessionLaunchOrigins(ctx, sessionIDs, 0); unread.Read(ctx, apiv3.UnreadPartStructureCrews, err) {
			owner := domain.Actor{Kind: domain.ActorOperator, UserID: ownerUserID}
			for sessionID, reading := range origins {
				if shown := reading.ShownTo(owner).Shown(); shown != nil {
					snap.StructureOrigins[sessionID] = shown
				}
			}
		}
	}
	snap.Unread = unread.List()
	return snap, nil
}

func isUISpawnActionType(actionType string) bool {
	return actionType == domain.ActionTypeSessionSpawn
}

func applyUISessionGoldenSpawns(snap *UISessionsSnapshot) {
	for _, sr := range snap.Sessions {
		if sr.SpawnActionID == nil {
			continue
		}
		// Requested levels come from the action at spawn_action_id whatever
		// its type; only SpawnedByAgora depends on the action type.
		if lvl := domain.ParseActionLaunchLevel(sr.SpawnParameters); lvl != "" {
			snap.RequestedLevels[sr.ID] = lvl
		}
		if isUISpawnActionType(sr.SpawnActionType) {
			snap.SpawnedByAgora[sr.ID] = true
		}
	}
}

func collectUISessionsIDs(rows []sessionports.UISessionListRow) ([]int64, []int64, []int64, []int64) {
	sessionIDs := make([]int64, 0, len(rows))
	machineIDs := make([]int64, 0, len(rows))
	agentIDs := make([]int64, 0, len(rows))
	var legacySpawnIDs []int64
	seenMachines := make(map[int64]struct{}, len(rows))
	seenAgents := make(map[int64]struct{}, len(rows))
	for _, sr := range rows {
		sessionIDs = append(sessionIDs, sr.ID)
		if sr.SpawnActionID == nil {
			legacySpawnIDs = append(legacySpawnIDs, sr.ID)
		}
		if _, ok := seenMachines[sr.MachineID]; !ok {
			seenMachines[sr.MachineID] = struct{}{}
			machineIDs = append(machineIDs, sr.MachineID)
		}
		if _, ok := seenAgents[sr.AgentID]; !ok {
			seenAgents[sr.AgentID] = struct{}{}
			agentIDs = append(agentIDs, sr.AgentID)
		}
	}
	return sessionIDs, machineIDs, agentIDs, legacySpawnIDs
}

func applyUISessionActions(snap *UISessionsSnapshot, actions []sessionports.SessionOpenActionRow, legacySpawnIDs []int64) {
	legacySet := make(map[int64]struct{}, len(legacySpawnIDs))
	for _, id := range legacySpawnIDs {
		legacySet[id] = struct{}{}
	}
	for _, a := range actions {
		applyLegacySpawnAction(snap, a, legacySet)
		if !a.IsFinished {
			applyOpenSessionAction(snap, a)
		}
	}
}

func applyLegacySpawnAction(snap *UISessionsSnapshot, a sessionports.SessionOpenActionRow, legacySet map[int64]struct{}) {
	if _, ok := legacySet[a.TargetSessionID]; !ok || !isUISpawnActionType(a.Type) {
		return
	}
	snap.SpawnedByAgora[a.TargetSessionID] = true
}

func applyOpenSessionAction(snap *UISessionsSnapshot, a sessionports.SessionOpenActionRow) {
	ref := UISessionsActionRef{
		ID:          a.ID,
		State:       a.State,
		RequestedAt: a.RequestedAt,
	}
	switch a.Type {
	case domain.ActionTypeSessionCompact:
		if _, exists := snap.CompactionBySess[a.TargetSessionID]; !exists {
			snap.CompactionBySess[a.TargetSessionID] = ref
		}
	case domain.ActionTypeSessionTerminate:
		if _, exists := snap.RequestedEndBySess[a.TargetSessionID]; !exists {
			snap.RequestedEndBySess[a.TargetSessionID] = ref
		}
	case domain.ActionTypeSessionEffortSet:
		if _, exists := snap.RequestedEffortBySess[a.TargetSessionID]; !exists {
			ref.Level = extractActionEffortLevel(a.Parameters)
			snap.RequestedEffortBySess[a.TargetSessionID] = ref
		}
	}
}

func applyUIInstallations(snap *UISessionsSnapshot, installs []sessionports.UIInstallationRow) {
	snap.Installations = installs
	if len(installs) == 0 {
		return
	}
	type instKey struct {
		machineID int64
		tool      string
	}
	capsByKey := make(map[instKey][]byte, len(installs))
	for _, inst := range installs {
		k := instKey{machineID: inst.MachineID, tool: inst.Tool}
		if _, exists := capsByKey[k]; !exists {
			capsByKey[k] = inst.Capabilities
		}
	}
	for i := range snap.Sessions {
		if len(snap.Sessions[i].InstCaps) > 0 {
			continue
		}
		k := instKey{
			machineID: snap.Sessions[i].MachineID,
			tool:      strings.ToLower(snap.Sessions[i].AgentType),
		}
		if caps, ok := capsByKey[k]; ok {
			snap.Sessions[i].InstCaps = caps
		}
	}
}

func extractActionEffortLevel(raw []byte) string {
	params := shared.ReadStoredObject(raw)
	for _, key := range []string{"reasoning", "level", "effort"} {
		if lvl, ok := shared.StoredValue[string](params[key]); ok && lvl != "" {
			return lvl
		}
	}
	return ""
}

func applySessionTakeovers(snap *UISessionsSnapshot, takeovers []domain.SessionTakeover) {
	snap.Takeovers = takeovers
	for _, tr := range takeovers {
		snap.SpawnedByAgora[tr.SuccessorID] = true
		if _, exists := snap.TakeoverOfBySess[tr.SuccessorID]; !exists {
			snap.TakeoverOfBySess[tr.SuccessorID] = UISessionsTakeoverRef{
				ID:   tr.PreviousID,
				Code: tr.PreviousCode,
				Name: tr.PreviousName,
			}
		}
	}
}

// isUsageSpawnActionType matches the spawn action type that gives a usage
// session a launcher and an origin thread.
func isUsageSpawnActionType(actionType string) bool {
	return actionType == domain.ActionTypeSessionSpawn
}

func (s *Service) ListSessionTakeoversByCode(ctx context.Context, userID int64, codes []string) ([]domain.SessionTakeover, error) {
	return s.stores.Takeovers.ListSessionTakeoversByCode(ctx, userID, codes)
}

func (s *Service) ListSessionShadesByCode(ctx context.Context, userID int64, codes []string) (map[string]int, error) {
	if s.stores.Shades == nil {
		return nil, nil
	}
	return s.stores.Shades.ListSessionShadesByCode(ctx, userID, codes)
}
