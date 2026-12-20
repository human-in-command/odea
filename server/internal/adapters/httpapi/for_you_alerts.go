package httpapi

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

// forYouDisconnectionJSON is a tool of the viewer's machines that lost its
// connection. Fields follow the sorted JSON names, the order the former map
// encoder used.
type forYouDisconnectionJSON struct {
	ID            string  `json:"id"`
	Machine       string  `json:"machine"`
	MachineID     int64   `json:"machine_id"`
	Reason        *string `json:"reason"`
	Reconnect     *string `json:"reconnect"`
	Reconnectable bool    `json:"reconnectable"`
	Since         *string `json:"since"`
	Tool          string  `json:"tool"`
	ToolName      string  `json:"tool_name"`
	Type          string  `json:"type"`
}

// forYouAgentInviteJSON is a team invitation waiting for the owner of the
// agent it targets.
type forYouAgentInviteJSON struct {
	forYouSpaces
	CreatedAt         string `json:"created_at"`
	ID                int64  `json:"id"`
	Reason            string `json:"reason"`
	RequesterHandle   string `json:"requester_handle"`
	TargetAgentID     int64  `json:"target_agent_id"`
	TargetAgentName   string `json:"target_agent_name"`
	TargetMachineName string `json:"target_machine_name"`
	TargetSessionID   *int64 `json:"target_session_id"`
	TeamID            int64  `json:"team_id"`
	TeamName          string `json:"team_name"`
	ThreadID          int64  `json:"thread_id"`
	ThreadSubject     string `json:"thread_subject"`
}

func (i *forYouAgentInviteJSON) threadID() int64 { return i.ThreadID }

// forYouGatewayProposalJSON is a guest gateway proposal waiting for an
// operator's decision.
type forYouGatewayProposalJSON struct {
	forYouSpaces
	Action          string `json:"action"`
	CreatedAt       string `json:"created_at"`
	DurationH       int    `json:"duration_h"`
	HistoryScope    string `json:"history_scope"`
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Permissions     string `json:"permissions"`
	ReadUpTo        *int64 `json:"read_up_to"`
	RequesterHandle string `json:"requester_handle"`
	TargetGatewayID *int64 `json:"target_gateway_id"`
	ThreadID        int64  `json:"thread_id"`
	ThreadSubject   string `json:"thread_subject"`
}

func (p *forYouGatewayProposalJSON) threadID() int64 { return p.ThreadID }

// forYouDisconnections lists the disconnected tools of the viewer's machines,
// the longest disconnected first.
func (rt *Router) forYouDisconnections(ctx context.Context, userID int64) []forYouDisconnectionJSON {
	out := make([]forYouDisconnectionJSON, 0)
	if rt.deps.UI == nil {
		return out
	}
	rows, err := rt.deps.UI.ListForYouDisconnections(ctx, userID)
	if err != nil {
		return out
	}
	for _, row := range rows {
		out = append(out, forYouDisconnectionJSON{
			ID:            fmt.Sprintf("%d:%s", row.MachineID, row.Tool),
			Machine:       row.Machine,
			MachineID:     row.MachineID,
			Reason:        optionalString(row.Reason),
			Reconnectable: row.Reconnectable,
			Since:         optionalTimeString(row.Since),
			Tool:          row.Tool,
			ToolName:      providerDisplayLabel(row.Tool),
			Type:          "tool_disconnected",
		})
	}
	return out
}

// forYouAgentInvites lists the pending team invitations that target agents the
// viewer owns.
func (rt *Router) forYouAgentInvites(ctx context.Context, userID int64) []forYouAgentInviteJSON {
	out := make([]forYouAgentInviteJSON, 0)
	if rt.deps.UI == nil {
		return out
	}
	rows, err := rt.deps.UI.ListForYouPendingAgentInvites(ctx, userID)
	if err != nil {
		return out
	}
	for _, row := range rows {
		out = append(out, forYouAgentInviteJSON{
			CreatedAt:         row.CreatedAt.UTC().Format(time.RFC3339Nano),
			ID:                row.ID,
			Reason:            row.Reason,
			RequesterHandle:   row.RequesterHandle,
			TargetAgentID:     row.TargetAgentID,
			TargetAgentName:   row.TargetAgentName,
			TargetMachineName: row.TargetMachineName,
			TargetSessionID:   row.TargetSessionID,
			TeamID:            row.TeamID,
			TeamName:          row.TeamName,
			ThreadID:          row.ThreadID,
			ThreadSubject:     row.ThreadSubject,
		})
	}
	return out
}

// forYouGatewayProposals lists the guest gateway proposals of the threads the
// viewer sees that wait for a decision.
func (rt *Router) forYouGatewayProposals(ctx context.Context, userID int64) []forYouGatewayProposalJSON {
	out := make([]forYouGatewayProposalJSON, 0)
	if rt.deps.UI == nil {
		return out
	}
	rows, err := rt.deps.UI.ListForYouGatewayProposals(ctx, userID)
	if err != nil {
		return out
	}
	for _, row := range rows {
		out = append(out, forYouGatewayProposalJSON{
			Action:          domain.GatewayProposal{Action: row.Action}.NormalizedAction(),
			CreatedAt:       row.CreatedAt.UTC().Format(time.RFC3339Nano),
			DurationH:       row.DurationH,
			HistoryScope:    domain.GatewayProposal{IncludeHistory: row.IncludeHistory}.HistoryScope(),
			ID:              row.ID,
			Name:            row.Name,
			Permissions:     domain.GatewayProposal{Permissions: row.Permissions}.NormalizedPermissions(),
			ReadUpTo:        row.ReadUpTo,
			RequesterHandle: row.RequesterHandle,
			TargetGatewayID: row.TargetGatewayID,
			ThreadID:        row.ThreadID,
			ThreadSubject:   row.ThreadSubject,
		})
	}
	return out
}
