package domain

type StructureChange struct {
	Kind   StructureChangeKind
	Object StructureObject
	Key    string
	Field  string
	Effect StructureEffect
}
