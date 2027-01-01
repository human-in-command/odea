package domain

const (
	StructureNameMax    = 100
	StructurePurposeMax = 300
)

type Structure struct {
	Name    string           `json:"name"`
	Purpose string           `json:"purpose"`
	Plan    StructurePlan    `json:"plan"`
	Layout  *StructureLayout `json:"layout,omitempty"`
}
