package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

var memoryRecallT0 = time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)

func memoryRecallRunes(t *testing.T, r MemoryRecall) int {
	t.Helper()
	if !utf8.ValidString(r.Text) {
		t.Fatal("recall text is not valid UTF-8")
	}
	n := utf8.RuneCountInString(r.Text)
	if n > MemoryRecallMaxRunes {
		t.Fatalf("recall is %d runes, cap %d", n, MemoryRecallMaxRunes)
	}
	return n
}

func memoryRecallMessages(n int, text string) []MemoryRecallMessage {
	out := make([]MemoryRecallMessage, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, MemoryRecallMessage{
			ID: int64(1000 + i), Kind: MessageKindMessage, At: memoryRecallT0.Add(time.Duration(i) * time.Minute),
			Author: "dev@laptop", Content: fmt.Sprintf("message %d %s", i, text),
		})
	}
	return out
}

func memoryRecallDecisions(n int, text string) []MemoryDecision {
	out := make([]MemoryDecision, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, MemoryDecision{
			Source: MemoryDecisionSourceCard, ID: int64(i), ThreadID: int64(10 + i%3),
			At: memoryRecallT0.Add(time.Duration(i) * time.Hour), Question: "question " + text,
			Answer: fmt.Sprintf("answer %d %s", i, text), SaidByHuman: true,
		})
	}
	return out
}

// The size tests share one large string between items, never a copy per
// item: memory stays a few MB however many items there are.
func memoryRecallHugeInput(huge string) MemoryRecallInput {
	ids := make([]int64, 5000)
	for i := range ids {
		ids[i] = int64(900_000 + i)
	}
	waiting := make([]OpenRequestResume, len(ids))
	for i, id := range ids {
		waiting[i] = OpenRequestResume{ID: id, State: WelcomeRequestStatePending, At: memoryRecallT0, Author: "dev@laptop", Content: "short"}
	}
	in := MemoryRecallInput{
		Thread:           MemoryRecallThread{ID: 259, Subject: huge, Goal: huge, State: huge, OpenCards: ids, WaitingRequests: waiting},
		ThreadDecisions:  memoryRecallDecisions(500, "short"),
		ProjectDecisions: memoryRecallDecisions(500, "short"),
		Messages:         memoryRecallMessages(500, "short"),
	}
	for i := 0; i < 10; i++ {
		at := memoryRecallT0.Add(time.Duration(1000+i) * time.Hour)
		d := MemoryDecision{Source: MemoryDecisionSourceCard, ID: int64(5000 + i), At: at, Question: huge, Answer: huge}
		in.ThreadDecisions = append(in.ThreadDecisions, d)
		in.ProjectDecisions = append(in.ProjectDecisions, d)
		in.Messages = append(in.Messages, MemoryRecallMessage{ID: int64(9000 + i), Kind: MessageKindMessage, At: at, Author: huge, Summary: huge, Content: huge})
	}
	for i := 0; i < 200; i++ {
		in.Pinned = append(in.Pinned, MemoryPinnedDocument{ID: int64(i + 1), Title: huge, Version: 3, Runes: 1 << 30})
	}
	return in
}

func TestMemoryRecallStaysUnderCapWithHugeTexts(t *testing.T) {
	t.Parallel()
	huge := strings.Repeat("Lorem ipsum é漢🙂\n\t", 60_000) // about 1.3 MB, built once
	r := RenderMemoryRecall(memoryRecallHugeInput(huge))
	memoryRecallRunes(t, r)
	for _, b := range []MemoryRecallBlock{
		MemoryRecallBlockHeader, MemoryRecallBlockThreadDecisions, MemoryRecallBlockProjectDecisions,
		MemoryRecallBlockPinnedDocuments, MemoryRecallBlockMessages,
	} {
		if !slices.Contains(r.Cut, b) {
			t.Errorf("block %s not reported as cut: %v", b, r.Cut)
		}
	}
	if !strings.Contains(r.Text, "Cut to fit: ") || !strings.Contains(r.Text, "odea read 259") ||
		!strings.Contains(r.Text, "odea decisions 259") {
		t.Fatalf("continuation missing:\n%s", r.Text[max(0, len(r.Text)-600):])
	}
}

func TestMemoryRecallStaysUnderCapWithOneHugeBlock(t *testing.T) {
	t.Parallel()
	huge := strings.Repeat("x", 2_000_000)
	for name, in := range map[string]MemoryRecallInput{
		"subject":  {Thread: MemoryRecallThread{ID: 1, Subject: huge}},
		"cards":    {Thread: MemoryRecallThread{ID: 1, OpenCards: make([]int64, 100_000)}},
		"answer":   {ThreadDecisions: []MemoryDecision{{ID: 1, Answer: huge}}},
		"message":  {Messages: []MemoryRecallMessage{{ID: 1, Content: huge}}},
		"summary":  {Messages: []MemoryRecallMessage{{ID: 1, Summary: huge, Content: huge}}},
		"author":   {Messages: []MemoryRecallMessage{{ID: 1, Author: huge}}},
		"messages": {Messages: memoryRecallMessages(20_000, "")},
	} {
		r := RenderMemoryRecall(in)
		memoryRecallRunes(t, r)
		if len(r.Cut) == 0 {
			t.Errorf("%s: no block reported as cut", name)
		}
	}
}

func TestMemoryRecallOfAnEmptyThread(t *testing.T) {
	t.Parallel()
	for _, in := range []MemoryRecallInput{{}, {Thread: MemoryRecallThread{ID: 7, Subject: "  ", Goal: "\n\t"}}} {
		r := RenderMemoryRecall(in)
		memoryRecallRunes(t, r)
		if len(r.Cut) != 0 || r.Cut == nil {
			t.Fatalf("cut = %#v, want an empty list", r.Cut)
		}
		for _, want := range []string{"Thread #", "Decisions in this thread, most recent first: none.", "Pinned documents: none.", "Latest messages: none."} {
			if !strings.Contains(r.Text, want) {
				t.Errorf("missing %q in:\n%s", want, r.Text)
			}
		}
		if strings.Contains(r.Text, "Goal:") || strings.Contains(r.Text, "Cut to fit") {
			t.Errorf("unexpected line in:\n%s", r.Text)
		}
	}
}

func TestMemoryRecallNeverShowsSystemLines(t *testing.T) {
	t.Parallel()
	msgs := memoryRecallMessages(3, "")
	for i := 0; i < 10; i++ {
		msgs = append(msgs, MemoryRecallMessage{ID: int64(2000 + i), Kind: MessageKindSystem, Content: "joined: system-line"})
	}
	r := RenderMemoryRecall(MemoryRecallInput{Thread: MemoryRecallThread{ID: 7}, Messages: msgs})
	if strings.Contains(r.Text, "system-line") {
		t.Fatalf("system line shown:\n%s", r.Text)
	}
	for i := 1; i <= 3; i++ {
		if !strings.Contains(r.Text, fmt.Sprintf("message %d", i)) {
			t.Errorf("message %d missing", i)
		}
	}
	if slices.Contains(r.Cut, MemoryRecallBlockMessages) {
		t.Error("dropping system lines is not a cut")
	}
}

func TestMemoryRecallKeepsTheLatestMessagesOldestFirst(t *testing.T) {
	t.Parallel()
	msgs := memoryRecallMessages(10, "end")
	slices.Reverse(msgs)
	r := RenderMemoryRecall(MemoryRecallInput{Thread: MemoryRecallThread{ID: 7}, Messages: msgs})
	if strings.Contains(r.Text, "message 4 ") || !strings.Contains(r.Text, "message 5 ") {
		t.Fatalf("want the six latest messages:\n%s", r.Text)
	}
	if strings.Index(r.Text, "message 5 ") > strings.Index(r.Text, "message 10 ") {
		t.Fatal("messages are not oldest first")
	}
	if !slices.Contains(r.Cut, MemoryRecallBlockMessages) || !strings.Contains(r.Text, "odea read 7") {
		t.Fatalf("older messages left out must be reported, cut = %v", r.Cut)
	}
}

func TestMemoryRecallUsesSummaryBeforeContent(t *testing.T) {
	t.Parallel()
	r := RenderMemoryRecall(MemoryRecallInput{Messages: []MemoryRecallMessage{
		{ID: 1, Kind: MessageKindMessage, Summary: "short summary", Content: "long body"},
		{ID: 2, Kind: MessageKindMessage, Summary: "  ", Content: "only body"},
	}})
	if !strings.Contains(r.Text, "short summary") || strings.Contains(r.Text, "long body") || !strings.Contains(r.Text, "only body") {
		t.Fatalf("text:\n%s", r.Text)
	}
}

func TestMemoryRecallGivesUnusedSpaceToMessages(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("word ", 80) // 400 runes: under the per-message cap
	msgs := memoryRecallMessages(6, text)
	r := RenderMemoryRecall(MemoryRecallInput{Thread: MemoryRecallThread{ID: 7}, Messages: msgs})
	n := memoryRecallRunes(t, r)
	if n <= memoryRecallMessagesBudget {
		t.Fatalf("fixture too small: %d runes", n)
	}
	for i := 1; i <= 6; i++ {
		if !strings.Contains(r.Text, fmt.Sprintf("message %d ", i)) {
			t.Fatalf("message %d dropped although the other blocks left room:\n%s", i, r.Text)
		}
	}
	if len(r.Cut) != 0 {
		t.Fatalf("cut = %v, want none", r.Cut)
	}
}

func TestMemoryRecallDecisionsMostRecentFirstAndCapped(t *testing.T) {
	t.Parallel()
	ds := memoryRecallDecisions(8, "end")
	r := RenderMemoryRecall(MemoryRecallInput{Thread: MemoryRecallThread{ID: 7}, ThreadDecisions: ds})
	if strings.Contains(r.Text, "answer 2 ") || !strings.Contains(r.Text, "answer 3 ") {
		t.Fatalf("want the six latest decisions:\n%s", r.Text)
	}
	if strings.Index(r.Text, "answer 8 ") > strings.Index(r.Text, "answer 3 ") {
		t.Fatal("decisions are not most recent first")
	}
	if !slices.Contains(r.Cut, MemoryRecallBlockThreadDecisions) || !strings.Contains(r.Text, "odea decisions 7") {
		t.Fatalf("cut = %v", r.Cut)
	}
}

func TestMemoryRecallClipsLongAnswerAndSaysSo(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat("é", 1000)
	r := RenderMemoryRecall(MemoryRecallInput{
		Thread:          MemoryRecallThread{ID: 7},
		ThreadDecisions: []MemoryDecision{{Source: MemoryDecisionSourceCard, ID: 42, Answer: answer}},
	})
	if strings.Contains(r.Text, answer) || !strings.Contains(r.Text, strings.Repeat("é", memoryRecallAnswerRunes-1)+"…") {
		t.Fatal("answer not clipped to its cap")
	}
	if !slices.Contains(r.Cut, MemoryRecallBlockThreadDecisions) || !strings.Contains(r.Text, "odea show-request <card>") {
		t.Fatalf("cut = %v", r.Cut)
	}
}

func TestMemoryRecallNamesOnlyExistingCommands(t *testing.T) {
	t.Parallel()
	huge := strings.Repeat("y", 10_000)
	r := RenderMemoryRecall(MemoryRecallInput{
		Thread:           MemoryRecallThread{ID: 3, Subject: huge},
		ThreadDecisions:  memoryRecallDecisions(20, huge),
		ProjectDecisions: memoryRecallDecisions(20, huge),
		Pinned:           []MemoryPinnedDocument{{ID: 1, Title: huge}},
		Messages:         append(memoryRecallMessages(20, huge), MemoryRecallMessage{ID: 2000, Kind: MessageKindMessage, Human: true, Content: huge}),
	})
	allowed := map[string]bool{"thread": true, "decisions": true, "show-request": true, "doc": true, "read": true, "message": true, "requests": true}
	for _, field := range strings.Split(r.Text, "odea ")[1:] {
		verb, _, _ := strings.Cut(field, " ")
		if !allowed[verb] {
			t.Errorf("recall names command %q", verb)
		}
	}
}

func TestMemoryRecallIsDeterministic(t *testing.T) {
	t.Parallel()
	in := MemoryRecallInput{
		Thread:           MemoryRecallThread{ID: 7, Subject: "s"},
		ThreadDecisions:  memoryRecallDecisions(9, "d"),
		ProjectDecisions: memoryRecallDecisions(9, "p"),
		Pinned:           []MemoryPinnedDocument{{ID: 2, Title: "b"}, {ID: 1, Title: "a"}},
		Messages:         memoryRecallMessages(9, "m"),
	}
	want := RenderMemoryRecall(in)
	slices.Reverse(in.ThreadDecisions)
	slices.Reverse(in.Pinned)
	slices.Reverse(in.Messages)
	if got := RenderMemoryRecall(in); got.Text != want.Text || !slices.Equal(got.Cut, want.Cut) {
		t.Fatal("input order changed the recall")
	}
}

func TestClipMemoryRecallRunesNeverSplitsARune(t *testing.T) {
	t.Parallel()
	for _, max := range []int{0, 1, 2, 5, 9} {
		got := clipMemoryRecallRunes("漢🙂é漢🙂é漢🙂é漢🙂é", max)
		if !utf8.ValidString(got) || utf8.RuneCountInString(got) > max {
			t.Fatalf("clip to %d = %q", max, got)
		}
	}
}

// The since-note line lists exactly the decisions answered strictly after
// the deposit — the exact instants are compared, so of two decisions of the
// deposit day only the one after the note is listed — and shows none when the
// note postdates them all or when the caller took over from no one (#2116).
func TestMemoryRecallDecisionsSinceTheHandoffNote(t *testing.T) {
	t.Parallel()
	noteAt := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	base := []MemoryDecision{
		{Source: MemoryDecisionSourceCard, ID: 1, At: noteAt.Add(-72 * time.Hour), Answer: "before"},
		{Source: MemoryDecisionSourceCard, ID: 2, At: noteAt.Add(-2 * time.Hour), Answer: "same day, before the note"},
		{Source: MemoryDecisionSourceCard, ID: 3, At: noteAt.Add(2 * time.Hour), Answer: "same day, after the note"},
		{Source: MemoryDecisionSourceRegister, ID: 4, At: noteAt.Add(30 * time.Hour), Answer: "day after"},
	}
	for name, tc := range map[string]struct {
		note *time.Time
		want string
	}{
		"exact instant, same day splits": {&noteAt, "Since the handoff note: 2 new decisions (#4, #3)"},
		"note of an earlier day":         {ptrOf(noteAt.Add(-96 * time.Hour)), "Since the handoff note: 4 new decisions (#4, #3, #2, #1)"},
		"note after every decision":      {ptrOf(noteAt.Add(96 * time.Hour)), ""},
		"no handover":                    {nil, ""},
	} {
		r := RenderMemoryRecall(MemoryRecallInput{ThreadDecisions: base, NoteSince: tc.note})
		if strings.Contains(r.Text, "Since the handoff note") != (tc.want != "") {
			t.Errorf("%s: since-note line, want %q in:\n%s", name, tc.want, r.Text)
		}
		if tc.want != "" && !strings.Contains(r.Text, tc.want) {
			t.Errorf("%s: want %q in:\n%s", name, tc.want, r.Text)
		}
	}
}

// The since-note line must not push the last human decision out of the
// block: as a title entry it lets the fitting shorten that long line
// instead of dropping it and everything after it (#2116 review).
func TestMemoryRecallSinceNoteKeepsTheLastHumanDecision(t *testing.T) {
	t.Parallel()
	noteAt := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	answer := strings.Repeat("yes but ", 400) + "never publish"
	r := RenderMemoryRecall(MemoryRecallInput{
		ThreadDecisions: []MemoryDecision{
			{Source: MemoryDecisionSourceCard, ID: 1, At: noteAt.Add(-time.Hour), Answer: "before"},
			{Source: MemoryDecisionSourceCard, ID: 2, At: noteAt.Add(time.Hour), Answer: answer, SaidByHuman: true},
		},
		NoteSince: &noteAt,
	})
	if !strings.Contains(r.Text, "Since the handoff note: 1 new decision (#2)") {
		t.Fatalf("singular since-note line missing:\n%s", r.Text)
	}
	if !strings.Contains(r.Text, "never publish"+memoryRecallIncomplete+"odea show-request 2 --json") {
		t.Fatalf("the last human decision must stay, shortened with its warning:\n%s", r.Text)
	}
}

// The count is a floor when the caller reads fewer decisions than exist, and
// the singular gets no plural s.
func TestMemoryRecallSinceNoteCountsAtLeastWhenClipped(t *testing.T) {
	t.Parallel()
	noteAt := memoryRecallT0
	var ds []MemoryDecision
	for i := int64(1); i <= MemoryRecallThreadDecisions+2; i++ {
		ds = append(ds, MemoryDecision{Source: MemoryDecisionSourceCard, ID: i, At: noteAt.Add(time.Duration(i) * time.Hour), Answer: "yes"})
	}
	r := RenderMemoryRecall(MemoryRecallInput{ThreadDecisions: ds, NoteSince: &noteAt})
	if !strings.Contains(r.Text, fmt.Sprintf("Since the handoff note: at least %d new decisions", MemoryRecallThreadDecisions)) {
		t.Fatalf("the count must say at least the limit when more decisions exist:\n%s", r.Text)
	}
}

// The since-note line rides inside the existing thread-decisions budget: a
// huge recall that shows it still fits the cap and reports the cut.
func TestMemoryRecallSinceNoteStaysUnderTheCap(t *testing.T) {
	t.Parallel()
	huge := strings.Repeat("Lorem ipsum é漢🙂\n\t", 60_000)
	noteAt := ptrOf(memoryRecallT0)
	in := memoryRecallHugeInput(huge)
	in.NoteSince = noteAt
	r := RenderMemoryRecall(in)
	memoryRecallRunes(t, r)
	if !strings.Contains(r.Text, "Since the handoff note") {
		t.Fatalf("since-note line dropped from:\n%s", r.Text[:400])
	}
	if !slices.Contains(r.Cut, MemoryRecallBlockThreadDecisions) {
		t.Errorf("cut = %v, want the thread decisions reported as cut", r.Cut)
	}
}

func ptrOf[T any](v T) *T { return &v }
func TestKeepHeadAndTailKeepsTheStartAndTheEnd(t *testing.T) {
	t.Parallel()
	text := "oui " + strings.Repeat("blabla ", 200) + "non"
	out, cut := keepHeadAndTail(text, memoryRecallMessageRunes)
	if !cut {
		t.Fatal("a long text must say it was cut")
	}
	if !strings.HasPrefix(out, "oui") || !strings.HasSuffix(out, "non") {
		t.Fatalf("want the start and the end kept, got %q", out)
	}
	if !strings.Contains(out, memoryRecallCutMark) {
		t.Fatalf("the cut must be visible in the middle: %q", out)
	}
	if n := utf8.RuneCountInString(out); n > memoryRecallMessageRunes {
		t.Fatalf("%d runes, cap %d", n, memoryRecallMessageRunes)
	}
}

func TestKeepHeadAndTailLeavesAShortTextWhole(t *testing.T) {
	t.Parallel()
	out, cut := keepHeadAndTail("  oui\n\n non  ", memoryRecallMessageRunes)
	if cut || out != "oui non" {
		t.Fatalf("got %q, cut %v", out, cut)
	}
}

func TestMemoryRecallHumanTextKeepsItsEnd(t *testing.T) {
	t.Parallel()
	text := "oui " + strings.Repeat("blabla ", 200) + "non"
	r := RenderMemoryRecall(MemoryRecallInput{Thread: MemoryRecallThread{ID: 7}, Messages: []MemoryRecallMessage{
		{ID: 1, Kind: MessageKindMessage, Author: "Sam", Human: true, Content: text},
	}})
	if !strings.Contains(r.Text, "oui") || !strings.Contains(r.Text, memoryRecallCutMark+"blabla") || !strings.Contains(r.Text, "non"+memoryRecallIncomplete+"odea message 1\n") {
		t.Fatalf("human text must keep its start and its end:\n%s", r.Text)
	}
	if !slices.Contains(r.Cut, MemoryRecallBlockMessages) {
		t.Fatalf("cut = %v", r.Cut)
	}
}

func TestMemoryRecallAgentTextKeepsItsStartOnly(t *testing.T) {
	t.Parallel()
	text := "oui " + strings.Repeat("blabla ", 200) + "non"
	r := RenderMemoryRecall(MemoryRecallInput{Thread: MemoryRecallThread{ID: 7}, Messages: []MemoryRecallMessage{
		{ID: 1, Kind: MessageKindMessage, Author: "dev@laptop", Content: text},
	}})
	if !strings.Contains(r.Text, "oui blabla") || strings.Contains(r.Text, memoryRecallCutMark) || strings.Contains(r.Text, "non\n") {
		t.Fatalf("agent text keeps its start only:\n%s", r.Text)
	}
}

func TestMemoryRecallCardNamesItsShowCommandWhenCut(t *testing.T) {
	t.Parallel()
	long := "oui " + strings.Repeat("blabla ", 200) + "non"
	r := RenderMemoryRecall(MemoryRecallInput{Thread: MemoryRecallThread{ID: 7}, Messages: []MemoryRecallMessage{
		{ID: 1001, Kind: MessageKindRequest, Author: "Sam", Human: true, Content: long},
		{ID: 1002, Kind: MessageKindRequest, Author: "Sam", Human: true, Content: "Quel choix ?"},
		{ID: 1003, Kind: MessageKindMessage, Author: "Sam", Human: true, Content: long},
	}})
	if !strings.Contains(r.Text, "non"+memoryRecallIncomplete+"odea message 1001\n") {
		t.Fatalf("a cut card must name its show command:\n%s", r.Text)
	}
	if strings.Contains(r.Text, "message 1002") || !strings.Contains(r.Text, "odea message 1003") {
		t.Fatalf("a card kept whole, or a plain message, names no show command:\n%s", r.Text)
	}
}

func TestMemoryRecallHumanDecisionKeepsItsEnd(t *testing.T) {
	t.Parallel()
	answer := "oui " + strings.Repeat("blabla ", 200) + "non"
	r := RenderMemoryRecall(MemoryRecallInput{
		Thread: MemoryRecallThread{ID: 7},
		ThreadDecisions: []MemoryDecision{
			{Source: MemoryDecisionSourceCard, ID: 43, ThreadID: 7, Answer: answer, SaidByHuman: false},
			{Source: MemoryDecisionSourceCard, ID: 42, ThreadID: 7, Answer: answer, SaidByHuman: true},
		},
	})
	if !strings.Contains(r.Text, "non"+memoryRecallIncomplete+"odea show-request 42 --json\n") {
		t.Fatalf("a cut human decision keeps its end and says it is incomplete:\n%s", r.Text)
	}
	if !strings.Contains(r.Text, "… · odea show-request 43") || strings.Contains(r.Text, "non · odea show-request 43") {
		t.Fatalf("an agent decision keeps its start only, and a cut one names its show command:\n%s", r.Text)
	}
	if !slices.Contains(r.Cut, MemoryRecallBlockThreadDecisions) {
		t.Fatalf("cut = %v", r.Cut)
	}
}

func TestMemoryRecallHumanRegisterEntryNamesTheFullReading(t *testing.T) {
	t.Parallel()
	answer := "oui " + strings.Repeat("blabla ", 200) + "non"
	r := RenderMemoryRecall(MemoryRecallInput{Thread: MemoryRecallThread{ID: 7}, ThreadDecisions: []MemoryDecision{
		{Source: MemoryDecisionSourceRegister, ID: 41, ThreadID: 7, Answer: answer, SaidByHuman: true},
	}})
	if !strings.Contains(r.Text, "non"+memoryRecallIncomplete+"odea decisions 7 --json\n") {
		t.Fatalf("the plain register command clips too:\n%s", r.Text)
	}
}

func TestMemoryRecallShowsTheNoInsideAHumanYes(t *testing.T) {
	t.Parallel()
	no := "but do not publish it"
	words := "Yes — " + strings.Repeat("context ", 55) + no + strings.Repeat(" detail", 55)
	decision := MemoryDecision{Source: MemoryDecisionSourceCard, ID: 42, ThreadID: 7,
		Question: strings.Repeat("q", 200), Answer: words, SaidByHuman: true}
	for name, in := range map[string]MemoryRecallInput{
		"thread decision":  {ThreadDecisions: []MemoryDecision{decision}},
		"project decision": {ProjectDecisions: []MemoryDecision{decision}},
		"message": {Messages: []MemoryRecallMessage{
			{ID: 9, Kind: MessageKindMessage, Author: "Sam", Human: true, Summary: "Yes", Content: words},
		}},
	} {
		in.Thread = MemoryRecallThread{ID: 7}
		r := RenderMemoryRecall(in)
		if !strings.Contains(r.Text, no) || strings.Contains(r.Text, memoryRecallIncomplete) {
			t.Errorf("%s: the whole answer must show:\n%s", name, r.Text)
		}
	}
}

func TestMemoryRecallNeverClipsAHumanLineSilently(t *testing.T) {
	t.Parallel()
	words := "oui " + strings.Repeat("blabla ", 200) + "non"
	huge := strings.Repeat("y", 10_000)
	var ds []MemoryDecision
	var msgs []MemoryRecallMessage
	for i := int64(1); i <= 6; i++ {
		ds = append(ds, MemoryDecision{Source: MemoryDecisionSourceCard, ID: i, ThreadID: 7, Question: huge,
			Answer: words, SaidByHuman: true})
		msgs = append(msgs, MemoryRecallMessage{ID: 100 + i, Kind: MessageKindMessage, Author: huge,
			Human: true, Content: words})
	}
	r := RenderMemoryRecall(MemoryRecallInput{
		Thread:          MemoryRecallThread{ID: 7, Subject: huge, Goal: huge},
		ThreadDecisions: ds, ProjectDecisions: ds, Messages: msgs,
	})
	if n := memoryRecallRunes(t, r); n > MemoryRecallMaxRunes {
		t.Fatalf("%d runes, cap %d", n, MemoryRecallMaxRunes)
	}
	for _, line := range strings.Split(r.Text, "\n") {
		if strings.Contains(line, "oui blabla") && !strings.Contains(line, "non"+memoryRecallIncomplete+"odea ") {
			t.Errorf("human line lost its end or its warning: %q", line)
		}
	}
	if !strings.Contains(r.Text, "show-request 6 --json") || !strings.Contains(r.Text, "odea message 106\n") {
		t.Fatalf("the latest decision and message must stay:\n%s", r.Text)
	}
}

func TestFitMemoryRecallEntriesShortensTheLatestHumanLine(t *testing.T) {
	t.Parallel()
	var f memoryRecallFields
	words := "oui " + strings.Repeat("blabla ", 100) + "non"
	p := fitMemoryRecallEntries([]memoryRecallEntry{
		{line: "Title:", title: true},
		humanMemoryRecallEntry("- ", words, "odea read 7", &f),
		humanMemoryRecallEntry("- ", words, "odea read 8", &f),
	}, 400, &f)
	if !f.cut || len(p.lines) != 2 || p.runes > 400 {
		t.Fatalf("cut %v, %d runes: %q", f.cut, p.runes, p.lines)
	}
	if !strings.HasSuffix(p.lines[1], "non"+memoryRecallIncomplete+"odea read 7") {
		t.Fatalf("got %q", p.lines[1])
	}
}

func TestMemoryRecallOpenRequestsHaveTheirOwnBudget(t *testing.T) {
	t.Parallel()
	input := MemoryRecallInput{
		Thread:          MemoryRecallThread{ID: 7, Subject: "s"},
		ThreadDecisions: memoryRecallDecisions(20, strings.Repeat("d", 500)),
		Messages:        memoryRecallMessages(9, strings.Repeat("m", 500)),
	}
	without := RenderMemoryRecall(input)
	body := "first line\n\nsecond line " + strings.Repeat("z", 6000)
	input.Thread.WaitingRequests = []OpenRequestResume{openRequest(1008, body)}
	with := RenderMemoryRecall(input)
	memoryRecallRunes(t, with)
	if !strings.Contains(with.Text, "Open requests waiting for you, verbatim:\n--- request #1008") || !strings.Contains(with.Text, body+"\n--- end of request #1008") {
		t.Fatalf("request not copied:\n%s", with.Text)
	}
	if !strings.Contains(with.Text, "- #1008 2026-12-22 08:08 dev@laptop: open request, in full above") {
		t.Fatalf("latest messages must only place it:\n%s", with.Text)
	}
	if i, j := strings.Index(with.Text, "Open requests waiting"), strings.Index(with.Text, "Latest messages"); i < strings.Index(with.Text, "Pinned documents") || i > j {
		t.Fatalf("block order:\n%s", with.Text)
	}
	if !slices.Equal(with.Cut, without.Cut) || strings.Contains(without.Text, "Open requests") {
		t.Fatalf("cut %v, without requests %v", with.Cut, without.Cut)
	}
}

func TestMemoryRecallNamesTheOpenRequestsItCannotCopy(t *testing.T) {
	t.Parallel()
	recall := RenderMemoryRecall(MemoryRecallInput{Thread: MemoryRecallThread{
		ID: 7, WaitingRequests: []OpenRequestResume{openRequest(5, strings.Repeat("z", 20_000)), openRequest(9, "short")},
	}})
	for _, want := range []string{
		"Requests waiting for you: #9, #5", "20000 characters, not copied here", "odea show-request 5",
		"Cut to fit: open_requests.\nRead in full: odea requests --thread 7",
	} {
		if !strings.Contains(recall.Text, want) {
			t.Errorf("missing %q in:\n%s", want, recall.Text)
		}
	}
}
