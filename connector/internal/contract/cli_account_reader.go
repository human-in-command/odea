package contract

import "errors"

var (
	ErrCLIMissing     = errors.New("command-line tool not found")
	ErrCLINotSignedIn = errors.New("command-line tool is not signed in")
)

type CLIAccountReader interface {
	Providers() []string
	ReadCLIAccount(binary string) (CLIAccount, error)
	ReadCLIToken(credentialsPath string) (AccountSecret, error)
}
