package apiv3

type StructureOrigin struct {
	CrewID      int64               `json:"crew_id"`
	StructureID int64               `json:"structure_id"`
	Version     int                 `json:"version"`
	Kind        StructureOriginKind `json:"kind"`
	Key         string              `json:"key"`
	Constraint  string              `json:"constraint,omitempty"`
}
