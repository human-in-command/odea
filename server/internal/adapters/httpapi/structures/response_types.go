package structures

import (
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type structureJSON struct {
	ID               int64                                                  `json:"id"`
	Version          int                                                    `json:"version"`
	State            domain.StructureVersionState                           `json:"state"`
	ValidatedVersion int                                                    `json:"validated_version,omitempty"`
	FollowedVersion  int                                                    `json:"followed_version"`
	Request          *structureChangeJSON                                   `json:"request,omitempty"`
	Structure        domain.Structure                                       `json:"structure"`
	Documents        map[domain.PlanDocumentKey]httpx.StructureDocumentJSON `json:"documents"`
	Missing          *structureMissingJSON                                  `json:"missing,omitempty"`
	Crews            []seatedCrewJSON                                       `json:"crews"`
	Attention        []attentionJSON                                        `json:"attention,omitempty"`
	Fill             *crewFillJSON                                          `json:"fill,omitempty"`
	ArchivedAt       *time.Time                                             `json:"archived_at,omitempty"`
}

type structureMissingJSON struct {
	Why      string               `json:"why"`
	WhatToDo string               `json:"what_to_do"`
	Resource string               `json:"resource"`
	ID       string               `json:"id,omitempty"`
	Fields   []apiv3.FieldProblem `json:"fields"`
	Problem  domain.PlanProblem   `json:"plan_problem"`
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
	ArchivedAt       *time.Time                   `json:"archived_at,omitempty"`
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
	Author      *httpx.StructureAuthorJSON   `json:"author,omitempty"`
}

func structureToJSON(view structuresapp.StructureView, seated map[int64]map[domain.SeatKey][]seatedSessionJSON) structureJSON {
	shown := view.Version.Snapshot().Structure
	shown.Layout = &view.Record.Layout
	var request *structureChangeJSON
	if view.VersionRequest != nil {
		line := changeToJSON(*view.VersionRequest)
		request = &line
	}
	return structureJSON{
		FollowedVersion: view.Record.FollowedVersion(), Request: request,
		ID: view.Record.ID, Version: view.Version.Number, State: view.Version.State(), ValidatedVersion: view.Record.LastValidated,
		Structure: shown, Documents: httpx.StructureDocumentsOf(view.Version.Documents, view.DocumentTitles), Missing: missingToJSON(view.Missing),
		Crews: seatedCrewsOf(httpx.StructureCrewsOf(view.Crews, view.DocumentTitles), seated), Attention: attentionToJSON(view.Attention),
		Fill: crewFillToJSON(view.Fill), ArchivedAt: utcOrNil(view.Record.ArchivedAt),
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
			ArchivedAt: utcOrNil(record.ArchivedAt),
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
		line.ValidatedAt = utcOrNil(entry.ValidatedAt)
		line.Author = httpx.StructureAuthorOf(entry.Author)
		versions = append(versions, line)
	}
	return structureHistoryJSON{Versions: versions}
}

func utcOrNil(moment *time.Time) *time.Time {
	if moment == nil {
		return nil
	}
	shown := moment.UTC()
	return &shown
}
