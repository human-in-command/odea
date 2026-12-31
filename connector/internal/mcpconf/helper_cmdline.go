package mcpconf

// Go's argument quoting does not match cmd.exe's, so the line is never rebuilt from an argument list.
// /S makes cmd strip only the first and the last quote.
func windowsHelperCmdLine(comspec, helper string) string {
	return `"` + comspec + `" /S /C "` + helper + `"`
}
