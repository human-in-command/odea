package localserver

import "io"

type UninstallOptions struct {
	Purge  bool
	Output io.Writer
}
