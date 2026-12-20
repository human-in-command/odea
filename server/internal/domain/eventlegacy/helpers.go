// Package eventlegacy holds the frozen deterministic EN/FR prose parsers
// for historical system lines written without structured event_data.
// No regexp is used, and no new prose patterns are added here.
package eventlegacy

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// TrimProse trims ASCII whitespace from s.
func TrimProse(s string) string {
	return strings.Trim(s, " \t\n\r")
}

// FirstLine returns the trimmed first line of s.
func FirstLine(s string) string {
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		return strings.TrimSpace(s[:idx])
	}
	return strings.TrimSpace(s)
}

// CleanQuoted unescapes a quoted span when valid, or unescapes \" sequences.
func CleanQuoted(s string) string {
	s = strings.TrimSpace(s)
	if unq, err := strconv.Unquote(`"` + s + `"`); err == nil {
		return unq
	}
	return strings.ReplaceAll(s, `\"`, `"`)
}

// CleanActor strips legacy operator prefixes and trailing period from an actor string.
func CleanActor(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "operator ")
	s = strings.TrimPrefix(s, "l'opérateur ")
	s = strings.TrimSuffix(s, ".")
	return strings.TrimSpace(s)
}

// SplitCommaList splits a comma-separated list of handles, dropping empty items.
func SplitCommaList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// StandaloneIndex returns the offset of the first standalone occurrence of tok
// (bounded by whitespace or string edges), or -1.
func StandaloneIndex(s, tok string) int {
	off := 0
	for {
		i := strings.Index(s[off:], tok)
		if i < 0 {
			return -1
		}
		i += off
		after := s[i+len(tok):]
		if (i == 0 || isSpaceByte(s[i-1])) && (after == "" || isSpaceByte(after[0])) {
			return i
		}
		off = i + 1
	}
}

// CutToken splits s around the first standalone occurrence of tok.
func CutToken(s, tok string) (string, string, bool) {
	i := StandaloneIndex(s, tok)
	if i < 0 {
		return "", "", false
	}
	return TrimProse(s[:i]), TrimProse(s[i+len(tok):]), true
}

// CutTokenAny cuts s at the first standalone token among toks (in order).
func CutTokenAny(s string, toks ...string) (string, string, bool) {
	for _, tok := range toks {
		if l, r, ok := CutToken(s, tok); ok {
			return l, r, true
		}
	}
	return "", "", false
}

// CutLit cuts a literal prefix, absorbing flexible spacing after it.
func CutLit(s, lit string) (string, bool) {
	if !strings.HasPrefix(s, lit) {
		return "", false
	}
	return strings.TrimLeft(s[len(lit):], " \t\n\r"), true
}

// CutLitAny cuts the first matching literal prefix among lits (in order).
func CutLitAny(s string, lits ...string) (string, bool) {
	for _, lit := range lits {
		if r, ok := CutLit(s, lit); ok {
			return r, true
		}
	}
	return "", false
}

// CutEndLit removes a trailing whitespace-separated literal segment.
func CutEndLit(s, lit string) string {
	if strings.HasSuffix(s, lit) && len(s) > len(lit) && isSpaceByte(s[len(s)-len(lit)-1]) {
		return TrimProse(s[:len(s)-len(lit)])
	}
	return s
}

// ParseQuotedSpan extracts the first quoted span ('"' or '«' opening, '"' or '»' closing),
// trimming inner padding, and returns the remainder after it.
func ParseQuotedSpan(s string) (string, string, bool) {
	start := strings.IndexAny(s, "\"«")
	if start < 0 {
		return "", "", false
	}
	_, w1 := utf8.DecodeRuneInString(s[start:])
	rest := s[start+w1:]
	end := strings.IndexAny(rest, "\"»")
	if end < 0 {
		return "", "", false
	}
	inner := TrimProse(rest[:end])
	if inner == "" {
		return "", "", false
	}
	_, w2 := utf8.DecodeRuneInString(rest[end:])
	return inner, rest[end+w2:], true
}

// ParseDigits reads the leading ASCII digits of s (leading spacing absorbed).
func ParseDigits(s string) (string, string, bool) {
	s = strings.TrimLeft(s, " \t\n\r")
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return "", "", false
	}
	return s[:i], strings.TrimLeft(s[i:], " \t\n\r"), true
}

// TakeWord returns the first spacing-delimited word and the rest.
func TakeWord(s string) (string, string) {
	s = strings.TrimLeft(s, " \t\n\r")
	i := 0
	for i < len(s) && !isSpaceByte(s[i]) {
		i++
	}
	return s[:i], strings.TrimLeft(s[i:], " \t\n\r")
}

// ColonQuoteIndex returns the first ':' of s whose remainder starts a quote.
func ColonQuoteIndex(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			if t := strings.TrimLeft(s[i+1:], " \t"); strings.HasPrefix(t, "\"") || strings.HasPrefix(t, "«") {
				return i
			}
		}
	}
	return -1
}

// ParseActorColonRest splits "actor: rest" at the first colon with content on both sides.
func ParseActorColonRest(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] != ':' {
			continue
		}
		actor := TrimProse(s[:i])
		rest := TrimProse(s[i+1:])
		if actor != "" && rest != "" {
			return actor, rest, true
		}
	}
	return "", "", false
}
