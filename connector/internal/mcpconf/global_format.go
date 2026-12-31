package mcpconf

type GlobalFormat int

const (
	// FormatDisabledKey: `"disabled": true` turns an entry off.
	FormatDisabledKey GlobalFormat = iota
	// FormatEnabledKey: `"enabled": false` turns an entry off.
	FormatEnabledKey
	// FormatEveryEntry: the tool has no off switch, every entry is loaded.
	FormatEveryEntry
)
