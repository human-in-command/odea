package structures

import (
	"encoding/json"

	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
)

type structurePlanBody = domain.StructurePlan

type draftBody struct {
	Name      string                           `json:"name" api:"required,min=1,max=100"`
	Purpose   string                           `json:"purpose" api:"required,max=300"`
	Plan      json.RawMessage                  `json:"plan" api:"required,type=@structurePlanBody"`
	Documents map[domain.PlanDocumentKey]int64 `json:"documents"`
	Reason    string                           `json:"reason" api:"max=500"`
}

type createStructureBody struct {
	draftBody
	Layout domain.StructureLayout `json:"layout"`
}

type saveStructureBody struct {
	draftBody
	BaseVersion int  `json:"base_version" api:"required"`
	ApplyNow    bool `json:"apply_now"`
}

type duplicateStructureBody struct {
	Name string `json:"name" api:"required,min=1,max=100"`
}

type validateStructureBody struct {
	decisionBody
	ValidatedVersion int `json:"validated_version" api:"required"`
}

type archiveStructureBody struct {
	Reason           string `json:"reason" api:"max=500"`
	DissolveOnlyCrew bool   `json:"dissolve_only_crew"`
}

type restoreStructureBody struct {
	Reason string `json:"reason" api:"max=500"`
}

type decisionBody struct {
	Reason   string `json:"reason" api:"max=500"`
	ApplyNow bool   `json:"apply_now"`
}

type installCrewBody struct {
	Name         string                           `json:"name" api:"required,min=1,max=100"`
	Version      int                              `json:"version" api:"required"`
	Mode         domain.CrewMode                  `json:"mode" api:"required"`
	RepositoryID *int64                           `json:"repository_id"`
	Documents    map[domain.PlanDocumentKey]int64 `json:"documents"`
	Reason       string                           `json:"reason" api:"max=500"`
}

type nameCrewDocumentsBody struct {
	Documents map[domain.PlanDocumentKey]int64 `json:"documents" api:"required"`
}

type replaceCrewBody struct {
	decisionBody
	StructureID int64 `json:"structure_id" api:"required"`
	Version     int   `json:"version" api:"required"`
}

type removeCrewBody struct {
	decisionBody
}

type acceptStructureRequestBody struct {
	Reason   string `json:"reason" api:"max=4000"`
	ApplyNow bool   `json:"apply_now"`
}

type refuseStructureRequestBody struct {
	Reason string `json:"reason" api:"max=4000"`
}

type switchCrewModeBody struct {
	Mode   domain.CrewMode `json:"mode" api:"required"`
	Reason string          `json:"reason" api:"max=500"`
}

type resumeCrewBody struct {
	LiftAbsence bool `json:"lift_absence"`
}

func (body draftBody) draft() (structuresapp.Draft, *domain.Refusal) {
	plan, refusal := domain.ReadStructurePlan(body.Plan)
	if refusal != nil {
		return structuresapp.Draft{}, refusal
	}
	return structuresapp.Draft{Name: body.Name, Purpose: body.Purpose, Plan: plan, Documents: body.Documents, Reason: body.Reason}, nil
}

func (body decisionBody) decision() structuresapp.Decision {
	return structuresapp.Decision{Reason: body.Reason, IsAppliedNow: body.ApplyNow}
}

func (body acceptStructureRequestBody) decision() structuresapp.Decision {
	return structuresapp.Decision{Reason: body.Reason, IsAppliedNow: body.ApplyNow}
}
