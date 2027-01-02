package httpx

import "odea/server/internal/domain"

type CrewRemovalSessionJSON struct {
	SessionID      int64                          `json:"session_id,omitempty"`
	ActionID       int64                          `json:"action_id,omitempty"`
	Seat           domain.SeatKey                 `json:"seat,omitempty"`
	SeatName       string                         `json:"seat_name,omitempty"`
	CountsFor      domain.SeatKey                 `json:"counts_for,omitempty"`
	CountsForName  string                         `json:"counts_for_name,omitempty"`
	Handle         string                         `json:"handle,omitempty"`
	Role           string                         `json:"role,omitempty"`
	MachineName    string                         `json:"machine_name,omitempty"`
	State          domain.CrewRemovalSessionState `json:"state"`
	MachineOffline bool                           `json:"machine_offline,omitempty"`
	OpenRequests   int                            `json:"open_requests,omitempty"`
}

func crewRemovalSessionsOf(items []domain.CrewRemovalSession) []CrewRemovalSessionJSON {
	out := make([]CrewRemovalSessionJSON, 0, len(items))
	for _, item := range items {
		out = append(out, CrewRemovalSessionJSON{
			SessionID:      item.SessionID,
			ActionID:       item.ActionID,
			Seat:           item.Seat,
			SeatName:       item.SeatName,
			CountsFor:      item.CountsFor,
			CountsForName:  item.CountsForName,
			Handle:         item.Handle,
			Role:           item.Role,
			MachineName:    item.MachineName,
			State:          item.State,
			MachineOffline: item.MachineOffline,
			OpenRequests:   item.OpenRequests,
		})
	}
	return out
}
