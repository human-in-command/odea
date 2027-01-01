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
	AloneRefusal   *Refusal
	IsInstallable  bool
	Human          WelcomeAskHuman
}
