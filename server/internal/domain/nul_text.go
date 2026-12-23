package domain

import (
	"strings"

	"odea/shared/apiv3"
)

// HoldsNUL reports whether a text holds the NUL character (U+0000), which the
// database cannot store.
func HoldsNUL(text string) bool { return strings.IndexByte(text, 0) >= 0 }

// NULTextRefusal refuses a text holding a NUL character. field is the name the
// contract gives the field, "" when unknown: never anything received, since a
// refusal is also recorded.
func NULTextRefusal(field string) *Refusal {
	subject := "A text of the request body"
	if field != "" {
		subject = "`" + field + "`"
	}
	return InvalidInput(
		apiv3.CodeInvalidField,
		subject+" holds a NUL character (U+0000), which Odea cannot store.",
		"Remove it and send again; send binary content as an attachment.",
	)
}
