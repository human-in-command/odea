package contract

// LinksShells declares how the tool ties shells to a session (#1641).
type LinksShells interface {
	ShellLink() ShellLink
}
