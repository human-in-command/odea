package domain

type AskedRun struct {
	Tool   string
	Model  string
	Effort string
	Level  CognitiveLevel
}

func (run AskedRun) levelWith(choices []LevelModelChoice) CognitiveLevel {
	if run.Tool == "" {
		return run.Level
	}
	return LevelRunBySession(run.Tool, run.Model, run.Effort, run.Level, choices)
}
