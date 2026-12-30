package toolupdate

type Layout struct {
	Package   string
	Installer func(resolved string) bool
}
