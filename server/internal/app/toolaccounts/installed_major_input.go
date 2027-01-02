package toolaccounts

type InstalledMajorInput struct {
	Major            string
	Version          string
	TestedMinVersion string
	TestedMaxVersion string
	CompatStatus     string
	UntestedMajor    bool
	IsDefault        bool
}
