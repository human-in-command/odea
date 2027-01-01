package structures

import (
	"time"

	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type structureJSON struct {
	ID               int64                                          `json:"id"`
	Version          int                                            `json:"version"`
	State            domain.StructureVersionState                   `json:"state"`
	ValidatedVersion int                                            `json:"validated_version,omitempty"`
	Structure        domain.Structure                               `json:"structure"`
	Documents        map[domain.PlanDocumentKey]defaultDocumentJSON `json:"documents"`
	Missing          *structureMissingJSON                          `json:"missing,omitempty"`
	Crews            []structureCrewJSON                            `json:"crews"`
	Attention        []attentionJSON                                `json:"attention,omitempty"`
}

type defaultDocumentJSON struct {
	ID    int64  `json:"id"`
	Title string `json:"title,omitempty"`
}

type structureMissingJSON struct {
	Why      string               `json:"why"`
	WhatToDo string               `json:"what_to_do"`
	Resource string               `json:"resource"`
	ID       string               `json:"id,omitempty"`
	Fields   []apiv3.FieldProblem `json:"fields"`
	Problem  domain.PlanProblem   `json:"plan_problem"`
}

type structureCrewJSON struct {
	ID           int64                                          `json:"id"`
	Name         string                                         `json:"name"`
	RepositoryID *int64                                         `json:"repository_id,omitempty"`
	Version      int                                            `json:"version"`
	Mode         domain.CrewMode                                `json:"mode"`
	Holders      map[domain.SeatKey]int                         `json:"holders"`
	Documents    map[domain.PlanDocumentKey]defaultDocumentJSON `json:"documents,omitempty"`
}

type structureListJSON struct {
	Structures []structureLineJSON `json:"structures"`
}

type structureLineJSON struct {
	ID               int64                        `json:"id"`
	Name             string                       `json:"name"`
	Purpose          string                       `json:"purpose"`
	State            domain.StructureVersionState `json:"state"`
	Version          int                          `json:"version"`
	ValidatedVersion int                          `json:"validated_version,omitempty"`
	Attention        []attentionJSON              `json:"attention,omitempty"`
}

type structureHistoryJSON struct {
	Versions []structureHistoryEntryJSON `json:"versions"`
}

type structureHistoryEntryJSON struct {
	Number      int                          `json:"number"`
	State       domain.StructureVersionState `json:"state"`
	CreatedAt   time.Time                    `json:"created_at"`
	ValidatedAt *time.Time                   `json:"validated_at,omitempty"`
	Reason      string                       `json:"reason,omitempty"`
	Author      *structureAuthorJSON         `json:"author,omitempty"`
}

type structureAuthorJSON struct {
	SessionID   int64  `json:"session_id"`
	SessionCode string `json:"session_code"`
	Role        string `json:"role,omitempty"`
	Agent       string `json:"agent"`
}

func structureToJSON(view structuresapp.StructureView) structureJSON {
	shown := view.Version.Snapshot().Structure
	shown.Layout = &view.Record.Layout
	return structureJSON{
		ID: view.Record.ID, Version: view.Version.Number, State: view.Version.State(), ValidatedVersion: view.Record.LastValidated,
		Structure: shown, Documents: documentsToJSON(view.Version.Documents, view.DocumentTitles), Missing: missingToJSON(view.Missing),
		Crews: crewsToJSON(view.Crews, view.DocumentTitles), Attention: attentionToJSON(view.Attention),
	}
}

func missingToJSON(missing *domain.Refusal) *structureMissingJSON {
	if missing == nil {
		return nil
	}
	key, _ := missing.ID.(string)
	problem, _ := missing.PlanProblem()
	return &structureMissingJSON{
		Why: missing.Why, WhatToDo: missing.WhatToDo, Resource: missing.Resource, ID: key, Fields: missing.Fields, Problem: problem,
	}
}

func structuresToJSON(records []domain.StructureRecord, attention map[int64][]domain.Attention) structureListJSON {
	lines := make([]structureLineJSON, 0, len(records))
	for _, record := range records {
		lines = append(lines, structureLineJSON{
			ID: record.ID, Name: record.Name, Purpose: record.Purpose, State: record.State(),
			Version: record.LastVersion, ValidatedVersion: record.LastValidated, Attention: attentionToJSON(attention[record.ID]),
		})
	}
	return structureListJSON{Structures: lines}
}

func historyToJSON(history []domain.StructureHistoryEntry) structureHistoryJSON {
	versions := make([]structureHistoryEntryJSON, 0, len(history))
	for _, entry := range history {
		line := structureHistoryEntryJSON{
			Number: entry.Number, State: entry.State, CreatedAt: entry.CreatedAt.UTC(), Reason: entry.Reason,
		}
		if entry.ValidatedAt != nil {
			validatedAt := entry.ValidatedAt.UTC()
			line.ValidatedAt = &validatedAt
		}
		line.Author = authorToJSON(entry.Author)
		versions = append(versions, line)
	}
	return structureHistoryJSON{Versions: versions}
}

func authorToJSON(author *domain.StructureAuthor) *structureAuthorJSON {
	if author == nil {
		return nil
	}
	return &structureAuthorJSON{SessionID: author.SessionID, SessionCode: author.SessionCode, Role: author.Role, Agent: author.Agent}
}

func documentsToJSON(documents map[domain.PlanDocumentKey]int64, titles map[int64]string) map[domain.PlanDocumentKey]defaultDocumentJSON {
	shown := make(map[domain.PlanDocumentKey]defaultDocumentJSON, len(documents))
	for key, documentID := range documents {
		shown[key] = defaultDocumentJSON{ID: documentID, Title: titles[documentID]}
	}
	return shown
}

func crewsToJSON(crews []domain.CrewAtWork, titles map[int64]string) []structureCrewJSON {
	shown := make([]structureCrewJSON, 0, len(crews))
	for _, crew := range crews {
		shown = append(shown, structureCrewJSON{
			ID: crew.ID, Name: crew.Name, RepositoryID: crew.RepositoryID, Version: crew.Version, Mode: crew.Mode, Holders: crew.Held,
			Documents: documentsToJSON(crew.Documents, titles),
		})
	}
	return shown
}
