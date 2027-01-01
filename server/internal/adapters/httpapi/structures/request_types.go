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
	BaseVersion int `json:"base_version" api:"required"`
}

type duplicateStructureBody struct {
	Name string `json:"name" api:"required,min=1,max=100"`
}

type validateStructureBody struct {
	ValidatedVersion int `json:"validated_version" api:"required"`
}

func (body draftBody) draft() (structuresapp.Draft, *domain.Refusal) {
	plan, refusal := domain.ReadStructurePlan(body.Plan)
	if refusal != nil {
		return structuresapp.Draft{}, refusal
	}
	return structuresapp.Draft{Name: body.Name, Purpose: body.Purpose, Plan: plan, Documents: body.Documents, Reason: body.Reason}, nil
}
