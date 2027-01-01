package domain

type StructureReplayGapCause string

const (
	StructureReplayAuthorUnknown StructureReplayGapCause = "author_unknown"
	StructureReplayTargetUnknown StructureReplayGapCause = "target_unknown"
)

func AllStructureReplayGapCauses() []StructureReplayGapCause {
	return []StructureReplayGapCause{StructureReplayAuthorUnknown, StructureReplayTargetUnknown}
}

func (value StructureReplayGapCause) Valid() bool {
	return inList(value, AllStructureReplayGapCauses())
}
