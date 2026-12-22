package apiv3

import (
	"slices"
	"strings"
)

// UsageReason says why the odea command was refused before it was sent. The
// connector reports it in the error slug of a command total
// ("usage:<reason>" or "usage:<reason>:<name>"); the server accepts a reason
// of this closed list and refuses another.
type UsageReason string

const (
	UsageUnknownCommand        UsageReason = "unknown_command"
	UsageUnknownOption         UsageReason = "unknown_option"
	UsageOptionWithoutValue    UsageReason = "option_without_value"
	UsageOptionUnexpectedValue UsageReason = "option_unexpected_value"
	UsageOptionRepeated        UsageReason = "option_repeated"
	UsageOptionRequired        UsageReason = "option_required"
	UsageArgumentMissing       UsageReason = "argument_missing"
	UsageArgumentExtra         UsageReason = "argument_extra"
	UsageNotAnInteger          UsageReason = "not_an_integer"
	UsageNotPositive           UsageReason = "not_positive"
	UsageNotAChoice            UsageReason = "not_a_choice"
	UsageTextMissing           UsageReason = "text_missing"
)

// UsageSlug is the error slug of a command refused as unreadable, without a
// reason too: what a former connector sends.
const UsageSlug = "usage"

// AllUsageReasons is the closed list.
func AllUsageReasons() []UsageReason {
	return []UsageReason{
		UsageUnknownCommand, UsageUnknownOption, UsageOptionWithoutValue,
		UsageOptionUnexpectedValue, UsageOptionRepeated, UsageOptionRequired,
		UsageArgumentMissing, UsageArgumentExtra, UsageNotAnInteger,
		UsageNotPositive, UsageNotAChoice, UsageTextMissing,
	}
}

// Valid: is r a reason of the closed list?
func (r UsageReason) Valid() bool { return slices.Contains(AllUsageReasons(), r) }

// Slug is the error slug that carries r and the name of the option or
// argument ("" without one). A reason outside the list gives the plain slug.
func (r UsageReason) Slug(name string) string {
	switch {
	case !r.Valid():
		return UsageSlug
	case name == "":
		return UsageSlug + ":" + string(r)
	}
	return UsageSlug + ":" + string(r) + ":" + name
}

// SplitUsageSlug reads a slug that claims a reason ("usage:…"). claimed false:
// another slug, left to the caller. The reason and the name are as written:
// the caller checks both.
func SplitUsageSlug(slug string) (reason UsageReason, name string, named, claimed bool) {
	rest, claimed := strings.CutPrefix(slug, UsageSlug+":")
	if !claimed {
		return "", "", false, false
	}
	r, name, named := strings.Cut(rest, ":")
	return UsageReason(r), name, named, true
}
