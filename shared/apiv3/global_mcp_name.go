package apiv3

import (
	"strings"
	"unicode/utf8"
)

// MaxGlobalMCPNameLen bounds, in characters, a global MCP server name Odea
// stores and accepts.
const MaxGlobalMCPNameLen = 200

// GlobalMCPNameProblem names why a global MCP server name is refused. The list
// is closed; GlobalMCPNameValid is the absence of a problem.
type GlobalMCPNameProblem string

// Global MCP name problems, in the order they are checked.
const (
	GlobalMCPNameValid            GlobalMCPNameProblem = ""
	GlobalMCPNameEmptyOrTooLong   GlobalMCPNameProblem = "empty_or_too_long"
	GlobalMCPNameURL              GlobalMCPNameProblem = "url"
	GlobalMCPNameControlCharacter GlobalMCPNameProblem = "control_character"
)

// ValidateGlobalMCPName is the single rule for a global MCP server name, used
// by the server (decisions, declaration) and by the connector (what it
// declares). Odea stores names only: after trimming, a name has 1 to
// MaxGlobalMCPNameLen characters, is never a URL and holds no control
// character. It returns the trimmed name and the first problem found.
func ValidateGlobalMCPName(raw string) (string, GlobalMCPNameProblem) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > MaxGlobalMCPNameLen {
		return name, GlobalMCPNameEmptyOrTooLong
	}
	if strings.Contains(name, "://") {
		return name, GlobalMCPNameURL
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return name, GlobalMCPNameControlCharacter
		}
	}
	return name, GlobalMCPNameValid
}
