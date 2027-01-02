package driver

type RefusalSource int

const (
	RefusalStderr RefusalSource = iota
	RefusalStdout
)
