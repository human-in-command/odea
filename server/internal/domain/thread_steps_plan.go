package domain

type ThreadStepsPlan struct {
	Changed         bool
	DeleteIDs       []int64
	Final           []ThreadStep
	ModifiedInPlace []bool
	ReinsertFrom    int
	Changes         []ThreadStepChange
}
