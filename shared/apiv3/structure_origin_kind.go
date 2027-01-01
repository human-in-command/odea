package apiv3

import "slices"

type StructureOriginKind string

const (
	StructureOriginKindSeat     StructureOriginKind = "seat"
	StructureOriginKindThread   StructureOriginKind = "thread"
	StructureOriginKindTemplate StructureOriginKind = "template"
)

func AllStructureOriginKinds() []StructureOriginKind {
	return []StructureOriginKind{StructureOriginKindSeat, StructureOriginKindThread, StructureOriginKindTemplate}
}

func (kind StructureOriginKind) Valid() bool { return slices.Contains(AllStructureOriginKinds(), kind) }
