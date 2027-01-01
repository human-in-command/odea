package mcpconf

type GlobalFormat int

const (
	FormatDisabledKey GlobalFormat = iota
	FormatEnabledKey
	FormatEveryEntry
)
