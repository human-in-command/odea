package httpx

import "odea/server/internal/domain"

type CrewRemovalThreadJSON struct {
	ThreadID                int64                          `json:"thread_id"`
	Subject                 string                         `json:"subject"`
	PlanObject              domain.CrewRemovalThreadObject `json:"plan_object"`
	PlanKey                 string                         `json:"plan_key"`
	OpenRequests            int                            `json:"open_requests,omitempty"`
	HasExternalParticipants bool                           `json:"has_external_participants,omitempty"`
}

func crewRemovalThreadsOf(items []domain.CrewRemovalThread) []CrewRemovalThreadJSON {
	out := make([]CrewRemovalThreadJSON, 0, len(items))
	for _, item := range items {
		out = append(out, CrewRemovalThreadJSON{
			ThreadID:                item.ThreadID,
			Subject:                 item.Subject,
			PlanObject:              item.PlanObject,
			PlanKey:                 item.PlanKey,
			OpenRequests:            item.OpenRequests,
			HasExternalParticipants: item.HasExternalParticipants,
		})
	}
	return out
}
