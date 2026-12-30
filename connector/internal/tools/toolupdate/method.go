package toolupdate

type Method int

const (
	MethodUnknown Method = iota
	MethodNPM
	MethodInstaller
	MethodSystem
)
