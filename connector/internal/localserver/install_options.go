package localserver

import (
	"crypto/ed25519"
	"io"
)

type InstallOptions struct {
	Port        int
	ReleaseURL  string
	Version     string
	NoService   bool
	TrustedKeys map[string]ed25519.PublicKey
	Output      io.Writer
}
