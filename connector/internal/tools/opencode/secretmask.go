package opencode

import (
	"io"

	"odea/connector/internal/tools/turnspine"
)

const maskedSecret = turnspine.MaskedSecret

func maskSecret(text string, secrets ...string) string {
	return turnspine.MaskSecret(text, secrets...)
}

func maskedWriter(w io.Writer, secrets ...string) io.WriteCloser {
	return turnspine.MaskedWriter(w, secrets...)
}
