package api

import (
	"net/http"

	"odea/shared/apiv3"
)

// Odea refuses a NUL in every free text. The check runs on the encoded body, so a text that really contains the six characters passes intact.

const (
	nulWhy      = "A text of the request body holds a NUL character (U+0000), which Odea cannot store."
	nulWhatToDo = "Remove it and send again; send binary content as an attachment."
)

// An odd run of backslashes before the six-byte escape is a real NUL; an even run is escaped text.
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

func nulBodyRefusal() *Refusal {
	raw := `{"error": "` + string(apiv3.CodeInvalidField) + `", "why": "` + nulWhy + `", "what_to_do": "` + nulWhatToDo + `"}`
	return DecodeRefusal(http.StatusUnprocessableEntity, []byte(raw))
}
