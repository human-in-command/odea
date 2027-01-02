package domain

type StructureSheet struct {
	Record         StructureRecord
	Version        StructureVersion
	DocumentTitles map[int64]string
	Missing        *Refusal
	Crews          []StructureSheetCrew
	HiddenCrews    int
	ComparedWith   int
	Comparison     *StructureComparison
	Install        StructureAnswer
	Request        *StructureChangeRecord
	VersionRequest *StructureChangeRecord
	Installed      *Crew
	Fill           *CrewFillResult
	Unread         error
	Human          WelcomeAskHuman
}
