package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"odea/shared/apiv3"
)

const (
	MemorySearchTimeout              = 2 * time.Second
	MemoryExcerptMaxRunes            = 200
	memoryExcerptLeadRunes           = 60
	memoryExcerptTitleRunes          = 80
	MemoryDecisionQuestionMaxRunes   = 500
	MemoryDecisionAnswerMaxRunes     = 1000
	MemoryDecisionAnswerTextMaxRunes = 1000
)

// AutomaticField shows the automatic mark to the human only, so it is not used here:
// an agent reading a search must not take an automatic answer for one the person typed.
type MemoryDecisionFields struct {
	Question   string
	Answer     string
	AnswerText string
	Automatic  bool
}

type MemoryMatch struct {
	Kind           MemoryResultKind
	ID             int64
	ThreadID       int64
	ThreadSubject  string
	At             time.Time
	AuthorAgentID  int64
	Title          string
	Text           string
	DeckState      DeckState
	Decision       MemoryDecisionSource
	DecisionFields MemoryDecisionFields
}

// It says how many matches a thread holds, never which ones.
type MemoryJoinable struct {
	ThreadID int64
	Subject  string
	Matches  int
}

type MemorySearchPage struct {
	Terms    []MemorySearchTerm
	Matches  []MemoryMatch
	Joinable []MemoryJoinable
	Next     *MemoryCursor
}

func CheckMemorySearchActor(actor Actor) *Refusal {
	switch actor.Kind {
	case ActorSession, ActorOperator:
		return nil
	case ActorMachine:
		return Forbidden(apiv3.CodeSessionRequired,
			"A search reads what one session may read, and this call names none.",
			"Provide X-Odea-Session alongside X-Odea-Token.")
	default:
		return Forbidden(apiv3.CodeAccessDenied,
			"This access does not allow searching.",
			"Search from a session or from the interface.")
	}
}

func MemoryMatchFromDecision(d MemoryDecision) MemoryMatch {
	text := d.Answer
	if d.Question != "" {
		text = d.Question + " → " + d.Answer
	}
	return MemoryMatch{
		Kind:     MemoryResultKindDecision,
		ID:       d.ID,
		ThreadID: d.ThreadID,
		At:       d.At,
		Text:     text,
		Decision: d.Source,
		DecisionFields: MemoryDecisionFields{
			Question:   clipMemoryRecallRunes(d.Question, MemoryDecisionQuestionMaxRunes),
			Answer:     clipMemoryRecallRunes(d.Choice, MemoryDecisionAnswerMaxRunes),
			AnswerText: clipMemoryRecallRunes(d.Words, MemoryDecisionAnswerTextMaxRunes),
			Automatic:  d.Automatic,
		},
	}
}

// A draft of any round holds text not delivered yet, so only sessions find it.
// A decision is never asked: its source already answered.
func (m MemoryMatch) ReadableBy(actor Actor, access ThreadReadAccess) bool {
	switch m.Kind {
	case MemoryResultKindThread:
		return access.ReadsContent()
	case MemoryResultKindMessage:
		return access.CanReadMessage(m.ID)
	case MemoryResultKindDocument:
		if actor.Kind != ActorSession && m.DeckState == DeckStateDraft {
			return false
		}
		return access.ReadsContent()
	default:
		return false
	}
}

func (m MemoryMatch) Cursor() MemoryCursor {
	return MemoryCursor{At: m.At.Truncate(time.Millisecond), Kind: m.Kind, ID: m.ID}
}

func SortMemoryMatches(ms []MemoryMatch) {
	slices.SortStableFunc(ms, func(a, b MemoryMatch) int {
		return cmp.Or(
			cmp.Compare(b.At.UnixMilli(), a.At.UnixMilli()),
			cmp.Compare(b.Kind, a.Kind),
			cmp.Compare(b.ID, a.ID),
		)
	})
}

func (m MemoryMatch) OpenCommand() string {
	switch m.Kind {
	case MemoryResultKindMessage:
		return fmt.Sprintf("odea message %d", m.ID)
	case MemoryResultKindDocument:
		return fmt.Sprintf("odea doc %d %d", m.ThreadID, m.ID)
	case MemoryResultKindDecision:
		if m.Decision == MemoryDecisionSourceCard {
			return fmt.Sprintf("odea show-request %d", m.ID)
		}
		return fmt.Sprintf("odea decisions %d", m.ThreadID)
	default:
		return fmt.Sprintf("odea thread %d", m.ThreadID)
	}
}

func (j MemoryJoinable) JoinCommand() string {
	return fmt.Sprintf(`odea join %d "<why>"`, j.ThreadID)
}

func (m MemoryMatch) Excerpt(terms []MemorySearchTerm) string {
	if m.Title == "" {
		return memoryExcerpt(m.Text, terms, MemoryExcerptMaxRunes)
	}
	title, _ := foldMemoryRecallText(m.Title, memoryExcerptTitleRunes)
	const separator = " — "
	body := memoryExcerpt(m.Text, terms, MemoryExcerptMaxRunes-len([]rune(title+separator)))
	if body == "" {
		return title
	}
	return title + separator + body
}

func memoryExcerpt(text string, terms []MemorySearchTerm, maxRunes int) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) <= maxRunes {
		return string(runes)
	}
	start := 0
	if at := findMemoryTerm(runes, terms); at > memoryExcerptLeadRunes {
		start = at - memoryExcerptLeadRunes
		for start < at && runes[start-1] != ' ' {
			start++
		}
	}
	if start == 0 {
		out, _ := foldMemoryRecallText(string(runes), maxRunes)
		return out
	}
	out, _ := foldMemoryRecallText(string(runes[start:]), maxRunes-1)
	return "…" + out
}

func findMemoryTerm(text []rune, terms []MemorySearchTerm) int {
	folded, origin := foldMemoryRunes(text)
	first := -1
	for _, t := range terms {
		for _, needle := range []string{t.Literal, t.Words[0]} {
			if at := indexMemoryWord(folded, needle); at >= 0 && (first < 0 || origin[at] < first) {
				first = origin[at]
				break
			}
		}
	}
	return first
}

func indexMemoryWord(folded []rune, needle string) int {
	want, _ := foldMemoryRunes([]rune(needle))
	if len(want) == 0 {
		return -1
	}
	for i := 0; i+len(want) <= len(folded); i++ {
		if i > 0 && (unicode.IsLetter(folded[i-1]) || unicode.IsDigit(folded[i-1])) {
			continue
		}
		if slices.Equal(folded[i:i+len(want)], want) {
			return i
		}
	}
	return -1
}

func foldMemoryRunes(text []rune) (folded []rune, origin []int) {
	folded, origin = make([]rune, 0, len(text)), make([]int, 0, len(text))
	for i, r := range text {
		if unicode.IsMark(r) {
			continue
		}
		r = unicode.ToLower(r)
		plain := []rune(foldLatinRune(r))
		if len(plain) == 0 {
			plain = []rune{r}
		}
		for _, p := range plain {
			folded, origin = append(folded, p), append(origin, i)
		}
	}
	return folded, origin
}
