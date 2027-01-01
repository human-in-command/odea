package domain

import "odea/shared/apiv3"

type StructureOrigin struct {
	CrewID      int64
	StructureID int64
	Version     int
	Kind        StructureObject
	Key         string
	Constraint  string
}

func (origin *StructureOrigin) Shown() *apiv3.StructureOrigin {
	if origin == nil {
		return nil
	}
	return &apiv3.StructureOrigin{
		CrewID: origin.CrewID, StructureID: origin.StructureID, Version: origin.Version,
		Kind: apiv3.StructureOriginKind(origin.Kind), Key: origin.Key, Constraint: apiv3.StructureOriginConstraint(origin.Constraint),
	}
}
