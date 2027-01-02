package httpx

import (
	"time"

	"odea/server/internal/domain"
)

type ForYouStructureRequestJSON struct {
	ID             int64                     `json:"id"`
	Gesture        domain.CrewChangeGesture  `json:"gesture"`
	StructureID    int64                     `json:"structure_id"`
	StructureName  string                    `json:"structure_name"`
	Reason         string                    `json:"reason"`
	CreatedAt      time.Time                 `json:"created_at"`
	Author         *StructureAuthorJSON      `json:"author,omitempty"`
	Setup          *StructureCrewSetupJSON   `json:"setup,omitempty"`
	Before         *StructureVersionRefJSON  `json:"before,omitempty"`
	After          *StructureVersionRefJSON  `json:"after,omitempty"`
	Comparison     StructureComparisonJSON   `json:"comparison"`
	SessionsBefore domain.PlanCount          `json:"sessions_before"`
	SessionsAfter  domain.PlanCount          `json:"sessions_after"`
	ModeBefore     domain.CrewMode           `json:"mode_before,omitempty"`
	ModeAfter      domain.CrewMode           `json:"mode_after,omitempty"`
	Crews          []StructureCrewJSON       `json:"crews"`
	HeldSeats      []domain.CrewHeldSeats    `json:"held_seats"`
	OpenThreads    []StructureOpenThreadJSON `json:"open_threads"`
	StayingThreads []string                  `json:"staying_threads,omitempty"`
	RemovalPreview *CrewRemovalPreviewJSON   `json:"removal_preview,omitempty"`
}
