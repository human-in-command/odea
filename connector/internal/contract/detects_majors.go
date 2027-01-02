package contract

type DetectsMajors interface {
	DetectMajors() ([]InstalledMajor, error)
}
