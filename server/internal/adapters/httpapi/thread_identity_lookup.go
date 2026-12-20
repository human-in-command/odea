package httpapi

import (
	"context"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type sessionRuntimeRow struct {
	code                      string
	role                      string
	machineID                 int64
	agentType                 string
	endedAt                   *time.Time
	lastSeenAt                time.Time
	model                     *string
	reasoning                 *string
	deliverer                 *string
	delivererAt               *time.Time
	heartbeatAt               *time.Time
	caps                      []byte
	ctxUsed                   *int
	ctxMax                    *int
	mNature                   *string
	mState                    *string
	mReason                   *string
	mMeasuredAt, mMeasuredFor *time.Time
	toolAccountID             *int64
	provider, accountLabel    string
	declaredModels            []DeclaredModelWindow
	presence                  *ports.SessionPresence
	deliveryBlocked           string
	hasDisconnection          bool
}

// lookupAgentIdentities reads the agents and sessions a view refers to, with
// everything their runtime state needs: deliverers, metrics, models, outages
// and presence.
func (rt *Router) lookupAgentIdentities(ctx context.Context, viewerUserID int64, agentIDs []int64, sessionIDs []int64) (map[int64]agentIdentityRow, map[int64]sessionRuntimeRow) {
	agents := make(map[int64]agentIdentityRow)
	sessInfo := make(map[int64]sessionRuntimeRow)
	if rt.deps.Messaging == nil {
		return agents, sessInfo
	}
	rt.loadAgentIdentityRows(ctx, viewerUserID, agentIDs, agents)
	if len(sessionIDs) == 0 {
		return agents, sessInfo
	}
	machIDs := rt.loadSessionRuntimeRows(ctx, sessionIDs, sessInfo)
	rt.addSessionMachineState(ctx, machIDs, sessInfo)
	rt.addSessionPresences(ctx, sessionIDs, sessInfo)
	return agents, sessInfo
}

// lookupThreadListIdentities fetches only the agent and session fields needed
// by thread list views (skipping session_deliverers, session_metrics, and
// installation model windows).
func (rt *Router) lookupThreadListIdentities(ctx context.Context, viewerUserID int64, agentIDs []int64, sessionIDs []int64) (map[int64]agentIdentityRow, map[int64]sessionRuntimeRow) {
	agents := make(map[int64]agentIdentityRow, len(agentIDs))
	sessInfo := make(map[int64]sessionRuntimeRow, len(sessionIDs))
	if rt.deps.Messaging == nil {
		return agents, sessInfo
	}
	rt.loadAgentIdentityRows(ctx, viewerUserID, agentIDs, agents)
	if len(sessionIDs) == 0 {
		return agents, sessInfo
	}
	rt.loadSessionListRows(ctx, sessionIDs, sessInfo)
	rt.addSessionPresences(ctx, sessionIDs, sessInfo)
	return agents, sessInfo
}

// loadAgentIdentityRows reads the agents into agents; the public name of the
// ones that belong to someone else is resolved apart.
func (rt *Router) loadAgentIdentityRows(ctx context.Context, viewerUserID int64, agentIDs []int64, agents map[int64]agentIdentityRow) {
	if len(agentIDs) == 0 {
		return
	}
	rows, err := rt.deps.Messaging.ListAgentIdentityRows(ctx, agentIDs)
	var foreignIDs []int64
	if err == nil {
		for _, r := range rows {
			row := agentIdentityRow{
				AgentID:          r.AgentID,
				Name:             r.Name,
				DisplayName:      r.DisplayName,
				Machine:          r.Machine,
				AgentType:        formatAgentTypeV3(r.AgentType),
				Repo:             r.Repo,
				Handle:           r.Handle,
				OwnerUserID:      r.OwnerUserID,
				OwnerDisplayName: r.OwnerDisplayName,
			}
			agents[r.AgentID] = row
			if isForeignOwner(viewerUserID, row.OwnerUserID) && !domain.IsHumanAgentType(row.AgentType) && !isGatewayParticipant(row.AgentType, row.Machine, row.Handle) {
				foreignIDs = append(foreignIDs, r.AgentID)
			}
		}
	}
	if len(foreignIDs) == 0 {
		return
	}
	for id, pn := range rt.resolvePublicAgentNames(ctx, foreignIDs, nil) {
		if row, ok := agents[id]; ok {
			row.PublicName = pn.Name
			row.PublicNameSource = pn.Source
			if row.OwnerDisplayName == "" {
				row.OwnerDisplayName = pn.Owner
			}
			agents[id] = row
		}
	}
}

// loadSessionRuntimeRows reads the sessions with their runtime state into
// sessInfo and returns the machines they run on.
func (rt *Router) loadSessionRuntimeRows(ctx context.Context, sessionIDs []int64, sessInfo map[int64]sessionRuntimeRow) []int64 {
	rows, err := rt.deps.Messaging.ListSessionRuntimeRows(ctx, sessionIDs)
	if err != nil {
		return nil
	}
	machSet := make(map[int64]struct{})
	for _, r := range rows {
		sessInfo[r.ID] = sessionRuntimeRow{
			code:            r.Code,
			role:            r.Role,
			machineID:       r.MachineID,
			agentType:       r.AgentType,
			endedAt:         r.EndedAt,
			lastSeenAt:      r.LastSeenAt,
			model:           r.Model,
			reasoning:       r.Reasoning,
			deliverer:       r.Deliverer,
			delivererAt:     r.DelivererAt,
			heartbeatAt:     r.HeartbeatAt,
			caps:            r.Caps,
			ctxUsed:         r.CtxUsed,
			ctxMax:          r.CtxMax,
			mNature:         r.MNature,
			mState:          r.MState,
			mReason:         r.MReason,
			mMeasuredAt:     r.MMeasuredAt,
			mMeasuredFor:    r.MMeasuredFor,
			deliveryBlocked: r.DeliveryBlocked,
			toolAccountID:   r.ToolAccountID,
			provider:        r.Provider,
			accountLabel:    r.AccountLabel,
		}
		machSet[r.MachineID] = struct{}{}
	}
	machIDs := make([]int64, 0, len(machSet))
	for mid := range machSet {
		machIDs = append(machIDs, mid)
	}
	return machIDs
}

// addSessionMachineState marks the sessions whose tool is in an outage on
// their machine and gives them the models their installation declares.
func (rt *Router) addSessionMachineState(ctx context.Context, machIDs []int64, sessInfo map[int64]sessionRuntimeRow) {
	if len(machIDs) == 0 {
		return
	}
	outages := rt.loadActiveToolOutages(ctx, machIDs, rt.deps.Clock.Now().UTC())
	for sid, sr := range sessInfo {
		if _, has := outages[toolOutageKey{machineID: sr.machineID, tool: strings.ToLower(strings.TrimSpace(sr.agentType))}]; has {
			sr.hasDisconnection = true
			sessInfo[sid] = sr
		}
	}
	declaredModels := loadInstallationDeclaredModels(ctx, rt.deps.DB, machIDs)
	for sid, sr := range sessInfo {
		sr.declaredModels = lookupDeclaredModelsForSession(declaredModels, sr.machineID, sr.agentType)
		sessInfo[sid] = sr
	}
}

// loadSessionListRows reads only what thread lists need of a session.
func (rt *Router) loadSessionListRows(ctx context.Context, sessionIDs []int64, sessInfo map[int64]sessionRuntimeRow) {
	rows, err := rt.deps.Messaging.ListSessionListRows(ctx, sessionIDs)
	if err != nil {
		return
	}
	for _, r := range rows {
		sessInfo[r.ID] = sessionRuntimeRow{
			code:          r.Code,
			role:          r.Role,
			model:         r.Model,
			toolAccountID: r.ToolAccountID,
			provider:      r.Provider,
			accountLabel:  r.AccountLabel,
		}
	}
}

// addSessionPresences gives the sessions their presence.
func (rt *Router) addSessionPresences(ctx context.Context, sessionIDs []int64, sessInfo map[int64]sessionRuntimeRow) {
	if rt.deps.Orchestration == nil {
		return
	}
	for sid, p := range rt.deps.Orchestration.GetSessionPresences(ctx, sessionIDs) {
		if sr, ok := sessInfo[sid]; ok {
			cp := p
			sr.presence = &cp
			sessInfo[sid] = sr
		}
	}
}
