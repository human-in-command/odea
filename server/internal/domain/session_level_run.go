package domain

func LevelRunBySession(tool, model, effort string, asked CognitiveLevel, choices []LevelModelChoice) CognitiveLevel {
	rank, known := EffortVariantRank(tool, model, effort, choices, nil)
	if !known {
		rank, known = EffectiveModelRank(tool, model, choices, nil)
	}
	if level := LevelRoles[LevelOfRank(rank)]; known && level != "" {
		return CognitiveLevel(level)
	}
	return asked
}
