package domain

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

func memoryTerms(t *testing.T, text string) []MemorySearchTerm {
	t.Helper()
	return mustMemoryQuery(t, MemorySearchInput{Text: text}).Terms
}

func TestMemorySearchActor(t *testing.T) {
	t.Parallel()
	for kind, want := range map[ActorKind]apiv3.RefusalCode{
		ActorSession:  "",
		ActorOperator: "",
		ActorMachine:  apiv3.CodeSessionRequired,
		ActorGateway:  apiv3.CodeAccessDenied,
		"":            apiv3.CodeAccessDenied,
	} {
		ref := CheckMemorySearchActor(Actor{Kind: kind})
		if (ref == nil) != (want == "") || (ref != nil && ref.Code != want) {
			t.Errorf("%q: refusal %v, want %q", kind, ref, want)
		}
	}
}

func TestMemoryMatchReadableBy(t *testing.T) {
	t.Parallel()
	session, human := Actor{Kind: ActorSession}, Actor{Kind: ActorOperator}
	from10 := ThreadReadAccess{Level: ThreadReadParticipant, ReadsFrom: 10}
	draft := MemoryMatch{Kind: MemoryResultKindDocument, ID: 1, DeckState: DeckStateDraft}
	for name, tc := range map[string]struct {
		match  MemoryMatch
		actor  Actor
		access ThreadReadAccess
		want   bool
	}{
		"message at the read point":     {MemoryMatch{Kind: MemoryResultKindMessage, ID: 10}, session, from10, true},
		"message before the read point": {MemoryMatch{Kind: MemoryResultKindMessage, ID: 9}, session, from10, false},
		"message of a free thread":      {MemoryMatch{Kind: MemoryResultKindMessage, ID: 10}, session, ThreadReadAccess{Level: ThreadReadFree}, false},
		"message without access":        {MemoryMatch{Kind: MemoryResultKindMessage, ID: 10}, session, NoThreadReadAccess(), false},
		"thread":                        {MemoryMatch{Kind: MemoryResultKindThread, ID: 1}, session, from10, true},
		"free thread":                   {MemoryMatch{Kind: MemoryResultKindThread, ID: 1}, session, ThreadReadAccess{Level: ThreadReadFree}, false},
		"draft for a session":           {draft, session, from10, true},
		"draft for a human":             {draft, human, from10, false},
		"delivered document":            {MemoryMatch{Kind: MemoryResultKindDocument, ID: 1, DeckState: DeckStateReady}, human, from10, true},
		"draft without access":          {draft, session, NoThreadReadAccess(), false},
		"unknown kind":                  {MemoryMatch{Kind: "file", ID: 1}, session, from10, false},
	} {
		if got := tc.match.ReadableBy(tc.actor, tc.access); got != tc.want {
			t.Errorf("%s: readable = %v, want %v", name, got, tc.want)
		}
	}
}

func TestSortMemoryMatchesFollowsTheCursor(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	ms := []MemoryMatch{
		{Kind: MemoryResultKindDecision, ID: 9, At: at.Add(900 * time.Microsecond)},
		{Kind: MemoryResultKindMessage, ID: 3, At: at},
		{Kind: MemoryResultKindMessage, ID: 4, At: at.Add(100 * time.Microsecond)},
		{Kind: MemoryResultKindThread, ID: 1, At: at},
		{Kind: MemoryResultKindDocument, ID: 1, At: at.Add(time.Millisecond)},
	}
	SortMemoryMatches(ms)
	got := make([]string, 0, len(ms))
	for _, m := range ms {
		got = append(got, string(m.Kind))
	}
	if want := "document thread message message decision"; strings.Join(got, " ") != want || ms[2].ID != 4 {
		t.Fatalf("order = %v (message first: %d), want %s", got, ms[2].ID, want)
	}
	back, ok := ParseMemoryCursor(ms[4].Cursor().Encode())
	if !ok || back != ms[4].Cursor() {
		t.Fatalf("cursor = %+v, %v; want %+v", back, ok, ms[4].Cursor())
	}
}

func TestMemoryMatchCommands(t *testing.T) {
	t.Parallel()
	for want, m := range map[string]MemoryMatch{
		"odea thread 7":          {Kind: MemoryResultKindThread, ID: 7, ThreadID: 7},
		"odea read 7 --since 41": {Kind: MemoryResultKindMessage, ID: 42, ThreadID: 7},
		"odea doc 7 3":           {Kind: MemoryResultKindDocument, ID: 3, ThreadID: 7},
		"odea show-request 42":   MemoryMatchFromDecision(MemoryDecision{Source: MemoryDecisionSourceCard, ID: 42, ThreadID: 7}),
		"odea decisions 7":       MemoryMatchFromDecision(MemoryDecision{Source: MemoryDecisionSourceRegister, ID: 5, ThreadID: 7}),
	} {
		if got := m.OpenCommand(); got != want {
			t.Errorf("open = %q, want %q", got, want)
		}
	}
	if got, want := (MemoryJoinable{ThreadID: 7}).JoinCommand(), `odea join 7 "<why>"`; got != want {
		t.Errorf("join = %q, want %q", got, want)
	}
}

func TestMemoryExcerptStartsNearTheWordFoundWhateverItsAccents(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("avant ", 100) + "la RELÈVE\n\ncommence " + strings.Repeat("après ", 100)
	got := MemoryMatch{Kind: MemoryResultKindMessage, Text: text}.Excerpt(memoryTerms(t, "releve"))
	if n := utf8.RuneCountInString(got); n > MemoryExcerptMaxRunes {
		t.Errorf("excerpt of %d runes", n)
	}
	if !strings.Contains(got, "la RELÈVE commence") || !strings.HasPrefix(got, "…avant") || !strings.HasSuffix(got, "…") {
		t.Errorf("excerpt = %q", got)
	}
}

func TestMemoryExcerptFindsAPathAsTyped(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("a mot ", 80) + "voir a/b.go ici " + strings.Repeat("fin ", 80)
	if got := (MemoryMatch{Text: text}).Excerpt(memoryTerms(t, "a/b.go")); !strings.Contains(got, "voir a/b.go ici") {
		t.Errorf("excerpt = %q", got)
	}
}

func TestMemoryExcerptNeverExceedsItsCap(t *testing.T) {
	t.Parallel()
	huge := strings.Repeat("é", 5000)
	for name, m := range map[string]MemoryMatch{
		"no space":         {Text: huge},
		"title and body":   {Title: huge, Text: strings.Repeat("mot ", 2000) + "bilan " + huge},
		"title only":       {Title: "Plan"},
		"nothing":          {},
		"no word found":    {Text: strings.Repeat("autre ", 500)},
		"short, multiline": {Text: "un\n deux\t trois"},
	} {
		got := m.Excerpt(memoryTerms(t, "bilan"))
		if n := utf8.RuneCountInString(got); n > MemoryExcerptMaxRunes || strings.ContainsAny(got, "\n\t") {
			t.Errorf("%s: excerpt of %d runes: %q", name, n, got)
		}
	}
	if got := (MemoryMatch{Title: "Plan", Text: "le bilan"}).Excerpt(nil); got != "Plan — le bilan" {
		t.Errorf("document excerpt = %q", got)
	}
}
