package structures

import (
	"time"

	"odea/server/internal/domain"
)

type structureChangesJSON struct {
	Changes []structureChangeJSON `json:"changes"`
}

type structureChangeJSON struct {
	ID          int64                     `json:"id"`
	Gesture     domain.CrewChangeGesture  `json:"gesture"`
	StructureID int64                     `json:"structure_id"`
	Version     int                       `json:"version"`
	CreatedAt   time.Time                 `json:"created_at"`
	Reason      string                    `json:"reason,omitempty"`
	Author      *structureAuthorJSON      `json:"author,omitempty"`
	Crews       []structureChangeCrewJSON `json:"crews"`
}

type structureChangeCrewJSON struct {
	ID                int64           `json:"id"`
	Name              string          `json:"name"`
	FormerStructureID int64           `json:"former_structure_id,omitempty"`
	FormerVersion     int             `json:"former_version,omitempty"`
	FormerMode        domain.CrewMode `json:"former_mode,omitempty"`
	Mode              domain.CrewMode `json:"mode"`
}

type structureComparisonJSON struct {
	Effect  domain.StructureEffect    `json:"effect"`
	Changes []structureDifferenceJSON `json:"changes"`
	Ready   []structureReadySeatJSON  `json:"ready"`
}

type structureDifferenceJSON struct {
	Kind   domain.StructureChangeKind `json:"kind"`
	Object domain.StructureObject     `json:"object"`
	Key    string                     `json:"key,omitempty"`
	Field  string                     `json:"field,omitempty"`
	Effect domain.StructureEffect     `json:"effect"`
}

type structureReadySeatJSON struct {
	Seat     domain.SeatKey                `json:"seat"`
	Sessions domain.StructureReadySessions `json:"sessions"`
}

func changesToJSON(changes []domain.StructureChangeRecord) structureChangesJSON {
	lines := make([]structureChangeJSON, 0, len(changes))
	for _, change := range changes {
		crews := make([]structureChangeCrewJSON, 0, len(change.Crews))
		for _, crew := range change.Crews {
			crews = append(crews, structureChangeCrewJSON{
				ID: crew.CrewID, Name: crew.CrewName, FormerStructureID: crew.FormerStructureID,
				FormerVersion: crew.FormerVersion, FormerMode: crew.FormerMode, Mode: crew.Mode,
			})
		}
		lines = append(lines, structureChangeJSON{
			ID: change.ID, Gesture: change.Gesture, StructureID: change.StructureID, Version: change.Version,
			CreatedAt: change.CreatedAt.UTC(), Reason: change.Reason, Author: authorToJSON(change.Author), Crews: crews,
		})
	}
	return structureChangesJSON{Changes: lines}
}

func comparisonToJSON(comparison domain.StructureComparison) structureComparisonJSON {
	shown := structureComparisonJSON{
		Effect:  comparison.Effect,
		Changes: make([]structureDifferenceJSON, 0, len(comparison.Changes)),
		Ready:   make([]structureReadySeatJSON, 0, len(comparison.Ready)),
	}
	for _, change := range comparison.Changes {
		shown.Changes = append(shown.Changes, structureDifferenceJSON{
			Kind: change.Kind, Object: change.Object, Key: change.Key, Field: change.Field, Effect: change.Effect,
		})
	}
	for _, seat := range comparison.Ready {
		shown.Ready = append(shown.Ready, structureReadySeatJSON{Seat: seat.Seat, Sessions: seat.Sessions})
	}
	return shown
}
