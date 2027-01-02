package httpx

import "odea/server/internal/domain"

type CrewRemovalPreviewJSON struct {
	CrewID            int64                    `json:"crew_id"`
	CrewName          string                   `json:"crew_name"`
	StructureID       int64                    `json:"structure_id"`
	StructureName     string                   `json:"structure_name"`
	ActiveCrewCount   int                      `json:"active_crew_count"`
	WaitingRemoval    bool                     `json:"waiting_removal"`
	StoppingSessions  []CrewRemovalSessionJSON `json:"stopping_sessions"`
	FreedSessions     []CrewRemovalSessionJSON `json:"freed_sessions"`
	ClosingThreads    []CrewRemovalThreadJSON  `json:"closing_threads"`
	DetachedThreads   []CrewRemovalThreadJSON  `json:"detached_threads"`
	PendingAgreements int                      `json:"pending_agreements"`
	OpenRequests      int                      `json:"open_requests"`
	ScheduledWakeups  int                      `json:"scheduled_wakeups"`
	OfflineMachines   []string                 `json:"offline_machines"`
}

func CrewRemovalPreviewOf(preview domain.CrewRemovalPreview) CrewRemovalPreviewJSON {
	out := CrewRemovalPreviewJSON{
		CrewID:            preview.CrewID,
		CrewName:          preview.CrewName,
		StructureID:       preview.StructureID,
		StructureName:     preview.StructureName,
		ActiveCrewCount:   preview.ActiveCrewCount,
		WaitingRemoval:    preview.WaitingRemoval,
		StoppingSessions:  crewRemovalSessionsOf(preview.StoppingSessions),
		FreedSessions:     crewRemovalSessionsOf(preview.FreedSessions),
		ClosingThreads:    crewRemovalThreadsOf(preview.ClosingThreads),
		DetachedThreads:   crewRemovalThreadsOf(preview.DetachedThreads),
		PendingAgreements: preview.PendingAgreements,
		OpenRequests:      preview.OpenRequests,
		ScheduledWakeups:  preview.ScheduledWakeups,
		OfflineMachines:   append([]string{}, preview.OfflineMachines...),
	}
	if out.OfflineMachines == nil {
		out.OfflineMachines = []string{}
	}
	return out
}
