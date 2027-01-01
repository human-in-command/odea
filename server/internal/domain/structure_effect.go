package domain

type StructureEffect string

const (
	StructureEffectNone     StructureEffect = "none"
	StructureEffectTightens StructureEffect = "tightens"
	StructureEffectWidens   StructureEffect = "widens"
)

func AllStructureEffects() []StructureEffect {
	return []StructureEffect{StructureEffectNone, StructureEffectTightens, StructureEffectWidens}
}

func (value StructureEffect) Valid() bool { return inList(value, AllStructureEffects()) }

func (value StructureEffect) and(other StructureEffect) StructureEffect {
	if value == StructureEffectWidens || other == StructureEffectNone {
		return value
	}
	return other
}

func widensWhen(changed bool) StructureEffect {
	if changed {
		return StructureEffectWidens
	}
	return StructureEffectNone
}
