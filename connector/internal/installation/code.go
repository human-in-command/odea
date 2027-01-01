package installation

// A pasted code can carry terminal leftovers (the end of a bracketed paste, `ESC[201~`,
// or a stray `~`). The client cleans them and names any malformed character, instead of
// sending the server a code it can only call unknown.

import (
	"fmt"
	"strings"
	"unicode"
)

// Must match the server's `ALPHABET` (domain/installation.py), the same characters.
const CodeAlphabet = "23456789ABCDEFGHJKMNPQRSTVWXYZ"

const CodeLength = 8

func CleanCode(raw string) (string, error) {
	s := strings.NewReplacer("\x1b[200~", "", "\x1b[201~", "").Replace(raw)
	s = strings.TrimFunc(s, func(r rune) bool { return r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r)) })
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if r == '-' || unicode.IsSpace(r) {
			continue
		}
		if !strings.ContainsRune(CodeAlphabet, r) {
			return "", fmt.Errorf("malformed code: character %q (valid characters: %s, e.g. K7QM-2XPA)", string(r), "digits 2-9 and uppercase letters without O, I, L or U")
		}
		b.WriteRune(r)
	}
	code := b.String()
	switch {
	case code == "":
		return "", fmt.Errorf("malformed code: empty (expected 8 characters, e.g. K7QM-2XPA)")
	case len(code) != CodeLength:
		return "", fmt.Errorf("malformed code: %d characters instead of %d (e.g. K7QM-2XPA)", len(code), CodeLength)
	}
	return code[:4] + "-" + code[4:], nil
}
