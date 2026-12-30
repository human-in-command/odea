package grammar

import (
	"errors"

	"odea/shared/apiv3"
)

func fault(code apiv3.UsageReason, cmd, format string, a ...any) *UsageError {
	e := usage(cmd, format, a...)
	e.Code = code
	return e
}

func about(err error, name string) error {
	var u *UsageError
	if errors.As(err, &u) {
		u.Name = name
	}
	return err
}

// aboutOption is about for the value of an option: what reads as a missing
// argument is there a missing value.
func aboutOption(err error, name string) error {
	var u *UsageError
	if errors.As(err, &u) && u.Code == apiv3.UsageArgumentMissing {
		u.Code = apiv3.UsageOptionWithoutValue
	}
	return about(err, name)
}

func (g *Grammar) Declares(command, name string) bool {
	cmd := g.Command(command)
	if cmd == nil {
		return false
	}
	for i := range cmd.Args {
		if cmd.Args[i].Name == name {
			return true
		}
	}
	allOf, _ := g.commandOptions(cmd)
	for _, o := range allOf {
		if o.Name == name {
			return true
		}
	}
	return false
}
