package apiv3

type StructureOrigin struct {
	CrewID      int64 `json:"crew_id"`
	StructureID int64 `json:"structure_id"`
	// The version of the structure, not of the crew or of the object it created.
	Version    int                       `json:"version"`
	Kind       StructureOriginKind       `json:"kind"`
	Key        string                    `json:"key"`
	Constraint StructureOriginConstraint `json:"constraint,omitempty"`
}
