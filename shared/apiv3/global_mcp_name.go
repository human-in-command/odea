package apiv3

import (
	"strings"
	"unicode/utf8"
)

const MaxGlobalMCPNameLen = 200

// GlobalMCPNameProblem names why a global MCP server name is refused. The list
// is closed; GlobalMCPNameValid is the absence of a problem.
type GlobalMCPNameProblem string

const (
	GlobalMCPNameValid            GlobalMCPNameProblem = ""
	GlobalMCPNameEmptyOrTooLong   GlobalMCPNameProblem = "empty_or_too_long"
	GlobalMCPNameURL              GlobalMCPNameProblem = "url"
	GlobalMCPNameControlCharacter GlobalMCPNameProblem = "control_character"
)

// Shared by the server and the connector: one rule for a global MCP name.
// A name is never a URL and holds no control character.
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
