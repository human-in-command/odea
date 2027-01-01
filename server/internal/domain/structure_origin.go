package domain

type StructureOrigin struct {
	CrewID      int64
	StructureID int64
	Version     int
	Kind        StructureObject
	Key         string
	Constraint  string
}
