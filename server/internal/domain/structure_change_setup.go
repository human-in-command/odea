package domain

type StructureChangeSetup struct {
	Name         string
	RepositoryID *int64
	Mode         CrewMode
}
