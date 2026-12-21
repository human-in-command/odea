package httpx

import (
	"context"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type SessionRuntimeRow struct {
	Code                      string
	Role                      string
	machineID                 int64
	AgentType                 string
	EndedAt                   *time.Time
	LastSeenAt                time.Time
	Model                     *string
	Reasoning                 *string
	Deliverer                 *string
	DelivererAt               *time.Time
	HeartbeatAt               *time.Time
	Caps                      []byte
	CtxUsed                   *int
	CtxMax                    *int
	MNature                   *string
	MState                    *string
	MReason                   *string
	MMeasuredAt, MMeasuredFor *time.Time
	ToolAccountID             *int64
	Provider, AccountLabel    string
	DeclaredModels            []DeclaredModelWindow
	Presence                  *ports.SessionPresence
	DeliveryBlocked           string
	HasDisconnection          bool
}

// LookupAgentIdentities reads the agents and sessions a view refers to, with
// everything their runtime state needs: deliverers, metrics, models, outages
// and presence.
func (rd *ReadModel) LookupAgentIdentities(ctx context.Context, viewerUserID int64, agentIDs []int64, sessionIDs []int64) (map[int64]AgentIdentityRow, map[int64]SessionRuntimeRow) {
	agents := make(map[int64]AgentIdentityRow)
	sessInfo := make(map[int64]SessionRuntimeRow)
	if rd.Messaging == nil {
		return agents, sessInfo
	}
	rd.loadAgentIdentityRows(ctx, viewerUserID, agentIDs, agents)
	if len(sessionIDs) == 0 {
		return agents, sessInfo
	}
	machIDs := rd.loadSessionRuntimeRows(ctx, sessionIDs, sessInfo)
	rd.addSessionMachineState(ctx, machIDs, sessInfo)
	rd.addSessionPresences(ctx, sessionIDs, sessInfo)
	return agents, sessInfo
}

// LookupThreadListIdentities fetches only the agent and session fields needed
// by thread list views (skipping session_deliverers, session_metrics, and
// installation model windows).
func (rd *ReadModel) LookupThreadListIdentities(ctx context.Context, viewerUserID int64, agentIDs []int64, sessionIDs []int64) (map[int64]AgentIdentityRow, map[int64]SessionRuntimeRow) {
	agents := make(map[int64]AgentIdentityRow, len(agentIDs))
	sessInfo := make(map[int64]SessionRuntimeRow, len(sessionIDs))
	if rd.Messaging == nil {
		return agents, sessInfo
	}
	rd.loadAgentIdentityRows(ctx, viewerUserID, agentIDs, agents)
	if len(sessionIDs) == 0 {
		return agents, sessInfo
	}
	rd.loadSessionListRows(ctx, sessionIDs, sessInfo)
	rd.addSessionPresences(ctx, sessionIDs, sessInfo)
	return agents, sessInfo
}

// loadAgentIdentityRows reads the agents into agents; the public name of the
// ones that belong to someone else is resolved apart.
func (rd *ReadModel) loadAgentIdentityRows(ctx context.Context, viewerUserID int64, agentIDs []int64, agents map[int64]AgentIdentityRow) {
	if len(agentIDs) == 0 {
		return
	}
	rows, err := rd.Messaging.ListAgentIdentityRows(ctx, agentIDs)
	var foreignIDs []int64
	if err == nil {
		for _, r := range rows {
			row := AgentIdentityRow{
				AgentID:          r.AgentID,
				Name:             r.Name,
				DisplayName:      r.DisplayName,
				Machine:          r.Machine,
				AgentType:        FormatAgentTypeV3(r.AgentType),
				Repo:             r.Repo,
				Handle:           r.Handle,
				OwnerUserID:      r.OwnerUserID,
				OwnerDisplayName: r.OwnerDisplayName,
			}
			agents[r.AgentID] = row
			if IsForeignOwner(viewerUserID, row.OwnerUserID) && !domain.IsHumanAgentType(row.AgentType) && !IsGatewayParticipant(row.AgentType, row.Machine, row.Handle) {
				foreignIDs = append(foreignIDs, r.AgentID)
			}
		}
	}
	if len(foreignIDs) == 0 {
		return
	}
	for id, pn := range rd.ResolvePublicAgentNames(ctx, foreignIDs, nil) {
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
func (rd *ReadModel) loadSessionRuntimeRows(ctx context.Context, sessionIDs []int64, sessInfo map[int64]SessionRuntimeRow) []int64 {
	rows, err := rd.Messaging.ListSessionRuntimeRows(ctx, sessionIDs)
	if err != nil {
		return nil
	}
	machSet := make(map[int64]struct{})
	for _, r := range rows {
		sessInfo[r.ID] = SessionRuntimeRow{
			Code:            r.Code,
			Role:            r.Role,
			machineID:       r.MachineID,
			AgentType:       r.AgentType,
			EndedAt:         r.EndedAt,
			LastSeenAt:      r.LastSeenAt,
			Model:           r.Model,
			Reasoning:       r.Reasoning,
			Deliverer:       r.Deliverer,
			DelivererAt:     r.DelivererAt,
			HeartbeatAt:     r.HeartbeatAt,
			Caps:            r.Caps,
			CtxUsed:         r.CtxUsed,
			CtxMax:          r.CtxMax,
			MNature:         r.MNature,
			MState:          r.MState,
			MReason:         r.MReason,
			MMeasuredAt:     r.MMeasuredAt,
			MMeasuredFor:    r.MMeasuredFor,
			DeliveryBlocked: r.DeliveryBlocked,
			ToolAccountID:   r.ToolAccountID,
			Provider:        r.Provider,
			AccountLabel:    r.AccountLabel,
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
func (rd *ReadModel) addSessionMachineState(ctx context.Context, machIDs []int64, sessInfo map[int64]SessionRuntimeRow) {
	if len(machIDs) == 0 {
		return
	}
	outages := rd.LoadActiveToolOutages(ctx, machIDs, rd.Clock.Now().UTC())
	for sid, sr := range sessInfo {
		if _, has := outages[ToolOutageKey{MachineID: sr.machineID, Tool: strings.ToLower(strings.TrimSpace(sr.AgentType))}]; has {
			sr.HasDisconnection = true
			sessInfo[sid] = sr
		}
	}
	declaredModels := rd.LoadInstallationDeclaredModels(ctx, machIDs)
	for sid, sr := range sessInfo {
		sr.DeclaredModels = LookupDeclaredModelsForSession(declaredModels, sr.machineID, sr.AgentType)
		sessInfo[sid] = sr
	}
}

// loadSessionListRows reads only what thread lists need of a session.
func (rd *ReadModel) loadSessionListRows(ctx context.Context, sessionIDs []int64, sessInfo map[int64]SessionRuntimeRow) {
	rows, err := rd.Messaging.ListSessionListRows(ctx, sessionIDs)
	if err != nil {
		return
	}
	for _, r := range rows {
		sessInfo[r.ID] = SessionRuntimeRow{
			Code:          r.Code,
			Role:          r.Role,
			Model:         r.Model,
			ToolAccountID: r.ToolAccountID,
			Provider:      r.Provider,
			AccountLabel:  r.AccountLabel,
		}
	}
}

// addSessionPresences gives the sessions their presence.
func (rd *ReadModel) addSessionPresences(ctx context.Context, sessionIDs []int64, sessInfo map[int64]SessionRuntimeRow) {
	for sid, p := range GetSessionPresences(ctx, rd.Ephemeral, sessionIDs) {
		if sr, ok := sessInfo[sid]; ok {
			cp := p
			sr.Presence = &cp
			sessInfo[sid] = sr
		}
	}
}

type ToolOutageKey struct {
	MachineID int64
	Tool      string
}

func (rd *ReadModel) LoadActiveToolOutages(ctx context.Context, machineIDs []int64, now time.Time) map[ToolOutageKey]domain.ToolOutage {
	out := make(map[ToolOutageKey]domain.ToolOutage)
	if rd.Sessions == nil || len(machineIDs) == 0 {
		return out
	}
	items, err := rd.Sessions.ListActiveToolOutages(ctx, machineIDs, now)
	if err != nil {
		return out
	}
	for _, item := range items {
		out[ToolOutageKey{MachineID: item.MachineID, Tool: item.Tool}] = item
	}
	return out
}

// ApplySessionRuntimeToIdent copies session code, role, model, and subscription
// fields from a SessionRuntimeRow onto an AgentIdentityRow when sid is present.
func ApplySessionRuntimeToIdent(ident *AgentIdentityRow, sid *int64, sessMap map[int64]SessionRuntimeRow) {
	if ident == nil || sid == nil {
		return
	}
	ident.SessionID = sid
	si, ok := sessMap[*sid]
	if !ok {
		return
	}
	if si.Code != "" {
		c := si.Code
		ident.SessionCode = &c
	}
	if si.Role != "" {
		r := si.Role
		ident.SessionRole = &r
	}
	ident.Model = si.Model
	ident.ToolAccountID = si.ToolAccountID
	ident.AccountProvider = si.Provider
	ident.AccountLabel = si.AccountLabel
}
