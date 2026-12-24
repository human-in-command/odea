package api

// Refusal of a request body holding a NUL character, seen on the encoded body.

import (
	"net/http"

	"odea/shared/apiv3"
)

// A NUL character cannot be stored by Odea: the server refuses it in every
// free text with the same message. The connector refuses the same way, on the
// encoded body, so a text that really contains the six characters `\u0000`
// passes intact instead of being mangled.

const (
	nulWhy      = "A text of the request body holds a NUL character (U+0000), which Odea cannot store."
	nulWhatToDo = "Remove it and send again; send binary content as an attachment."
)

// encodedHoldsNUL reports whether the encoded JSON body carries a NUL
// character: the encoder writes it as the six bytes `\u0000`, while a text
// that really contains those six characters gets its backslash escaped
// (`\\u0000`), so only an odd run of backslashes before the escape is a real
// NUL.
func encodedHoldsNUL(b []byte) bool {
	for i := 0; i+5 < len(b); i++ {
		if b[i] != '\\' || b[i+1] != 'u' || b[i+2] != '0' || b[i+3] != '0' || b[i+4] != '0' || b[i+5] != '0' {
			continue
		}
		run := 1
		for j := i - 1; j >= 0 && b[j] == '\\'; j-- {
			run++
		}
		if run%2 == 1 {
			return true
		}
	}
	return false
}

// nulBodyRefusal builds the connector-side twin of the server's NUL refusal,
// decoded from the canonical error body so it behaves exactly like one read
// off the wire.
func nulBodyRefusal() *Refusal {
	raw := `{"error": "` + string(apiv3.CodeInvalidField) + `", "why": "` + nulWhy + `", "what_to_do": "` + nulWhatToDo + `"}`
	return DecodeRefusal(http.StatusUnprocessableEntity, []byte(raw))
}
