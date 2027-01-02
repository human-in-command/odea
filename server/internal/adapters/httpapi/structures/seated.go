package structures

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type seatedCrewJSON struct {
	httpx.StructureCrewJSON
	Seated map[domain.SeatKey][]seatedSessionJSON `json:"seated"`
}

type seatedSessionJSON struct {
	ID          int64               `json:"id"`
	Code        string              `json:"code"`
	DisplayName string              `json:"display_name"`
	Repo        string              `json:"repo"`
	Machine     string              `json:"machine"`
	State       domain.SessionState `json:"state"`
}

func (handler *Handler) seatedSessions(ctx context.Context, occupants []domain.SeatOccupant) map[int64]map[domain.SeatKey][]seatedSessionJSON {
	if len(occupants) == 0 || handler.reads == nil {
		return nil
	}
	sessionIDs := make([]int64, 0, len(occupants))
	for _, occupant := range occupants {
		sessionIDs = append(sessionIDs, occupant.SessionID)
	}
	presences := httpx.GetSessionPresences(ctx, handler.reads.Ephemeral, sessionIDs)
	readings := handler.reads.LoadAnswerReadings(ctx, sessionIDs)
	seated := map[int64]map[domain.SeatKey][]seatedSessionJSON{}
	for _, occupant := range occupants {
		var presence *ports.SessionPresence
		if known, found := presences[occupant.SessionID]; found {
			presence = &known
		}
		answer := httpx.SessionAnswer(handler.reads.Clock.Now().UTC(), httpx.AnswerInputFor(httpx.SessionLiveStateInput{
			EndedAt: occupant.EndedAt, Deliverer: occupant.Deliverer, HeartbeatAt: occupant.HeartbeatAt, LastSeenAt: &occupant.LastSeenAt,
			Presence: presence, DeliveryBlocked: occupant.DeliveryBlocked, Hibernated: occupant.IsAsleep,
		}, readings[occupant.SessionID]))
		state := answer.State
		if state == "working" {
			state = domain.SessionStateBusy
		}
		if seated[occupant.CrewID] == nil {
			seated[occupant.CrewID] = map[domain.SeatKey][]seatedSessionJSON{}
		}
		seated[occupant.CrewID][occupant.Seat] = append(seated[occupant.CrewID][occupant.Seat], seatedSessionJSON{
			ID: occupant.SessionID, Code: occupant.Code, DisplayName: occupant.DisplayName, Repo: occupant.Repo, Machine: occupant.Machine, State: state,
		})
	}
	return seated
}

func seatedCrewsOf(crews []httpx.StructureCrewJSON, seated map[int64]map[domain.SeatKey][]seatedSessionJSON) []seatedCrewJSON {
	shown := make([]seatedCrewJSON, 0, len(crews))
	for _, crew := range crews {
		sessions := seated[crew.ID]
		if sessions == nil {
			sessions = map[domain.SeatKey][]seatedSessionJSON{}
		}
		shown = append(shown, seatedCrewJSON{StructureCrewJSON: crew, Seated: sessions})
	}
	return shown
}
