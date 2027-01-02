package contract

type InstalledMajor struct {
	Major         string
	Version       string
	Binary        string
	SourceVersion string
	Compatibility Compatibility
}
