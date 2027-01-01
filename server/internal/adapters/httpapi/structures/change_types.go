package structures

import (
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type structureChangesJSON struct {
	Changes []structureChangeJSON `json:"changes"`
}

type structureChangeJSON struct {
	ID          int64                         `json:"id"`
	Gesture     domain.CrewChangeGesture      `json:"gesture"`
	StructureID int64                         `json:"structure_id"`
	Version     int                           `json:"version"`
	State       domain.StructureChangeState   `json:"state"`
	CreatedAt   time.Time                     `json:"created_at"`
	Reason      string                        `json:"reason,omitempty"`
	Author      *httpx.StructureAuthorJSON    `json:"author,omitempty"`
	Setup       *httpx.StructureCrewSetupJSON `json:"setup,omitempty"`
	Answer      *structureChangeAnswerJSON    `json:"answer,omitempty"`
	Crews       []structureChangeCrewJSON     `json:"crews"`
	HiddenCrews int                           `json:"hidden_crews,omitempty"`
}

type structureChangeAnswerJSON struct {
	Reason     string    `json:"reason,omitempty"`
	AnsweredAt time.Time `json:"answered_at"`
}

type structureChangeCrewJSON struct {
	ID                int64                  `json:"id"`
	Name              string                 `json:"name"`
	FormerStructureID int64                  `json:"former_structure_id,omitempty"`
	FormerVersion     int                    `json:"former_version,omitempty"`
	FormerMode        domain.CrewMode        `json:"former_mode,omitempty"`
	Mode              domain.CrewMode        `json:"mode"`
	State             domain.CrewChangeState `json:"state,omitempty"`
	SettledAt         *time.Time             `json:"settled_at,omitempty"`
}

func changesToJSON(changes []domain.StructureChangeRecord) structureChangesJSON {
	lines := make([]structureChangeJSON, 0, len(changes))
	for _, change := range changes {
		lines = append(lines, changeToJSON(change))
	}
	return structureChangesJSON{Changes: lines}
}

func changeToJSON(change domain.StructureChangeRecord) structureChangeJSON {
	crews := make([]structureChangeCrewJSON, 0, len(change.Crews))
	for _, crew := range change.Crews {
		crews = append(crews, structureChangeCrewJSON{
			ID: crew.CrewID, Name: crew.CrewName, FormerStructureID: crew.FormerStructureID,
			FormerVersion: crew.FormerVersion, FormerMode: crew.FormerMode, Mode: crew.Mode,
			State: crew.State, SettledAt: crew.SettledAt,
		})
	}
	return structureChangeJSON{
		ID: change.ID, Gesture: change.Gesture, StructureID: change.StructureID, Version: change.Version,
		State: change.State, CreatedAt: change.CreatedAt.UTC(), Reason: change.Reason, Author: httpx.StructureAuthorOf(change.Author),
		Setup: httpx.StructureCrewSetupOf(change.Setup), Answer: changeAnswerToJSON(change.Answer), Crews: crews,
		HiddenCrews: change.HiddenCrews,
	}
}

func changeAnswerToJSON(answer *domain.StructureChangeAnswer) *structureChangeAnswerJSON {
	if answer == nil {
		return nil
	}
	return &structureChangeAnswerJSON{Reason: answer.Reason, AnsweredAt: answer.AnsweredAt.UTC()}
}
