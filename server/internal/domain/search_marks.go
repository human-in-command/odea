package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type SearchMarkScopeKind string

const (
	SearchMarkScopeOwner SearchMarkScopeKind = "owner"
	SearchMarkScopeTeam  SearchMarkScopeKind = "team"
)

type SearchMarkScope struct {
	Kind SearchMarkScopeKind
	ID   int64
}

func OwnerSearchMarkScope(ownerUserID int64) SearchMarkScope {
	return SearchMarkScope{Kind: SearchMarkScopeOwner, ID: ownerUserID}
}

func TeamSearchMarkScope(teamID int64) SearchMarkScope {
	return SearchMarkScope{Kind: SearchMarkScopeTeam, ID: teamID}
}

const (
	searchMarkKindWord    byte = 'w'
	searchMarkKindPrefix  byte = 'p'
	searchMarkKindLiteral byte = 'l'
)

const searchCompoundJoiners = "./@-_"

func searchMarkPurpose(scope SearchMarkScope) (string, error) {
	switch scope.Kind {
	case SearchMarkScopeOwner, SearchMarkScopeTeam:
	default:
		return "", fmt.Errorf("invalid search mark scope kind %q: %w", scope.Kind, ErrInvalidInput)
	}
	if scope.ID <= 0 {
		return "", fmt.Errorf("search mark scope id must be positive, got %d: %w", scope.ID, ErrInvalidInput)
	}
	return fmt.Sprintf("search_marks:%s:%d", scope.Kind, scope.ID), nil
}

func SearchMarks(ring SecretKeyRing, scope SearchMarkScope, texts ...string) ([]int64, error) {
	return SearchMarksWithKey(ring, ring.ActiveKeyID, scope, texts...)
}

func SearchMarksWithKey(ring SecretKeyRing, keyID string, scope SearchMarkScope, texts ...string) ([]int64, error) {
	purpose, err := searchMarkPurpose(scope)
	if err != nil {
		return nil, err
	}
	subkey, err := DeriveSubkey(ring, keyID, purpose)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, subkey)
	var marks []int64
	for _, text := range texts {
		if text == "" {
			continue
		}
		for _, w := range foldedSearchWords(text) {
			marks = appendWordAndPrefixMarks(marks, mac, w)
		}
		for _, compound := range foldedSearchCompounds(text) {
			marks = append(marks, computeSearchMark(mac, searchMarkKindLiteral, compound))
		}
	}
	return compactSortedMarks(marks), nil
}

func QuerySearchMarks(ring SecretKeyRing, keyID string, scope SearchMarkScope, terms []MemorySearchTerm) ([]int64, error) {
	purpose, err := searchMarkPurpose(scope)
	if err != nil {
		return nil, err
	}
	subkey, err := DeriveSubkey(ring, keyID, purpose)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, subkey)
	var marks []int64
	for _, term := range terms {
		for i, raw := range term.Words {
			w := foldAndCutSearchWord(raw)
			if w == "" {
				continue
			}
			kind := searchMarkKindWord
			if i == len(term.Words)-1 && term.Prefix {
				kind = searchMarkKindPrefix
			}
			marks = append(marks, computeSearchMark(mac, kind, w))
		}
	}
	return compactSortedMarks(marks), nil
}

func MatchMemorySearchTerms(text string, terms []MemorySearchTerm) bool {
	if len(terms) == 0 {
		return true
	}
	docWords := foldedSearchWords(text)
	if len(docWords) == 0 {
		return false
	}
	for _, term := range terms {
		if !matchMemorySearchTerm(docWords, term) {
			return false
		}
	}
	return true
}

func AnsweredCardSearchText(question, answerText string, options []string, answerOptions []int) string {
	parts := make([]string, 0, 2+len(answerOptions))
	if question != "" {
		parts = append(parts, question)
	}
	if answerText != "" {
		parts = append(parts, answerText)
	}
	parts = append(parts, chosenTexts(options, answerOptions)...)
	return strings.Join(parts, " ")
}

func matchMemorySearchTerm(docWords []string, term MemorySearchTerm) bool {
	want := make([]string, 0, len(term.Words))
	for _, raw := range term.Words {
		if w := foldAndCutSearchWord(raw); w != "" {
			want = append(want, w)
		}
	}
	if len(want) == 0 {
		return true
	}
	last := len(want) - 1
	for i := 0; i+len(want) <= len(docWords); i++ {
		matched := true
		for j := 0; j < last; j++ {
			if docWords[i+j] != want[j] {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		if term.Prefix {
			if strings.HasPrefix(docWords[i+last], want[last]) {
				return true
			}
		} else if docWords[i+last] == want[last] {
			return true
		}
	}
	return false
}

func appendWordAndPrefixMarks(marks []int64, mac hash.Hash, word string) []int64 {
	marks = append(marks, computeSearchMark(mac, searchMarkKindWord, word))
	runes := []rune(word)
	if len(runes) < MemorySearchPrefixMinRunes {
		return marks
	}
	for n := MemorySearchPrefixMinRunes; n <= len(runes); n++ {
		marks = append(marks, computeSearchMark(mac, searchMarkKindPrefix, string(runes[:n])))
	}
	return marks
}

func computeSearchMark(mac hash.Hash, kind byte, token string) int64 {
	mac.Reset()
	var prefix [2]byte
	prefix[0] = kind
	_, _ = mac.Write(prefix[:])
	_, _ = mac.Write([]byte(token))
	var sum [sha256.Size]byte
	mac.Sum(sum[:0])
	return int64(binary.BigEndian.Uint64(sum[:8]))
}

func compactSortedMarks(marks []int64) []int64 {
	if len(marks) == 0 {
		return nil
	}
	slices.Sort(marks)
	return slices.Compact(marks)
}

func foldSearchString(text string) string {
	folded, _ := foldMemoryRunes([]rune(text))
	return string(folded)
}

func foldAndCutSearchWord(raw string) string {
	folded := foldSearchString(raw)
	if folded == "" {
		return ""
	}
	cut, _ := cutMemorySearchWord(folded)
	return cut
}

func foldedSearchWords(text string) []string {
	rawWords := memorySearchWords(text)
	if len(rawWords) == 0 {
		return nil
	}
	out := make([]string, 0, len(rawWords))
	for _, raw := range rawWords {
		if w := foldAndCutSearchWord(raw); w != "" {
			out = append(out, w)
		}
	}
	return out
}

func isSearchWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

func isSearchCompoundRune(r rune) bool {
	if isSearchWordRune(r) {
		return true
	}
	switch r {
	case '.', '/', '@', '-', '_', '~':
		return true
	default:
		return false
	}
}

func foldedSearchCompounds(text string) []string {
	chunks := strings.FieldsFunc(text, func(r rune) bool {
		return !isSearchCompoundRune(r)
	})
	var out []string
	for _, chunk := range chunks {
		trimmed := trimSearchCompound(chunk)
		if trimmed == "" || !strings.ContainsAny(trimmed, searchCompoundJoiners) {
			continue
		}
		if !strings.ContainsFunc(trimmed, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		folded := foldSearchString(trimmed)
		if folded == "" || utf8.RuneCountInString(folded) > MemorySearchMaxLiteralRunes {
			continue
		}
		out = append(out, folded)
	}
	return out
}

func trimSearchCompound(chunk string) string {
	chunk = strings.TrimRightFunc(chunk, func(r rune) bool {
		return !isSearchWordRune(r) && r != '/'
	})
	return strings.TrimLeftFunc(chunk, func(r rune) bool {
		return !isSearchWordRune(r) && r != '/' && r != '.' && r != '~'
	})
}
