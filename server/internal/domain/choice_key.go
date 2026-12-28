package domain

import (
	"strings"
	"unicode"
)

func ChoiceKeyOf(label string) string {
	var buf strings.Builder
	prevUnderscore := false
	for _, char := range strings.ToLower(strings.TrimSpace(label)) {
		if mapped, ok := choiceAccentFold[char]; ok {
			char = mapped
		}
		switch {
		case (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9'):
			buf.WriteRune(char)
			prevUnderscore = false
		case char == '_' || char == '-' || unicode.IsSpace(char):
			if buf.Len() > 0 && !prevUnderscore {
				buf.WriteByte('_')
				prevUnderscore = true
			}
		}
		if buf.Len() >= choiceKeyMaxLen {
			break
		}
	}
	return normalizeLegacyChoiceKey(strings.Trim(buf.String(), "_"))
}

const choiceKeyMaxLen = 40

var choiceAccentFold = map[rune]rune{
	'à': 'a', 'á': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'å': 'a',
	'ç': 'c',
	'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e',
	'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i',
	'ñ': 'n',
	'ò': 'o', 'ó': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o',
	'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u',
	'ý': 'y', 'ÿ': 'y',
}
