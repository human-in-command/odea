package mcpconf

// windowsHelperCmdLine builds the command line given as is to CreateProcess for
// a headersHelper on Windows. Go's argument quoting does not match how cmd.exe
// reads its arguments, so the line is never recomposed from an argument list:
// `/S` makes cmd strip exactly the first and the last quote and keep the rest
// of the helper untouched.
func windowsHelperCmdLine(comspec, helper string) string {
	return `"` + comspec + `" /S /C "` + helper + `"`
}
