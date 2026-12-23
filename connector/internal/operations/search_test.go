package operations

import (
	"errors"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

// The clock is fixed on a day after the results, so that HM writes the day
// and the time, in Paris.
func fixedSearchClock(t *testing.T) {
	t.Helper()
	before := Now
	Now = func() time.Time { return time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { Now = before })
}

func searchReply(t *testing.T, raw string) any {
	t.Helper()
	v, err := pyjson.Load([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

const searchTwoResults = `{"results":[
 {"kind":"message","id":41,"thread_id":12,"thread_subject":"Release","at":"2026-12-22T10:00:00Z","author":"Alice","excerpt":"the migration is ready","open":"odea read 12 --since 40"},
 {"kind":"document","id":7,"thread_id":12,"thread_subject":"Release","at":"2026-12-21T08:30:00Z","excerpt":"Plan — the migration steps","open":"odea doc 12 7"}
],"joinable":[],"next":"2026-12-21T08:30:00Z|document|7"}`

// Results, one line each, then the cursor of the next page; the query carries
// every option the user typed, in the order of the server's parameters.
func TestSearchResultsAndNextPage(t *testing.T) {
	fixedSearchClock(t)
	g, seenSet := fakeOperations(searchReply(t, searchTwoResults), nil)
	out, err := g.search(A{
		"words":  grammar.List(grammar.Str("migration")),
		"in":     grammar.Str("messages"),
		"thread": grammar.Int64(12),
		"count":  grammar.Int64(5),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "22/12 11:00 message \"Release\" (#12) · Alice · the migration is ready → odea read 12 --since 40\n" +
		"21/12 09:30 document \"Release\" (#12) · Plan — the migration steps → odea doc 12 7\n" +
		"next page: --before 2026-12-21T08:30:00Z|document|7"
	if out.Text != want {
		t.Errorf("sortie\n got %q\nwant %q", out.Text, want)
	}
	if len(*seenSet) != 1 || (*seenSet)[0].method != "GET" ||
		(*seenSet)[0].path != "/api/v3/search?q=migration&in=messages&thread=12&limit=5" {
		t.Fatalf("appels : %+v", *seenSet)
	}
}

// A thread open to all that the session has not joined: a line with its
// number of results and the join command, and no excerpt. Only joinable
// threads means no "no result".
func TestSearchJoinableOnly(t *testing.T) {
	fixedSearchClock(t)
	g, _ := fakeOperations(searchReply(t, `{"results":[],"joinable":[
 {"thread_id":12,"subject":"Release","matches":3,"join":"odea join 12 \"<why>\""}
]}`), nil)
	out, err := g.search(A{"words": grammar.List(grammar.Str("migration"))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "joinable \"Release\" (#12) · 3 results to read once joined → odea join 12 \"<why>\""
	if out.Text != want {
		t.Errorf("sortie\n got %q\nwant %q", out.Text, want)
	}
}

// Results first, then the joinable threads, then the next page; a single
// match is written in the singular, and a thread with no subject is named by
// its number alone.
func TestSearchResultsThenJoinableThenNextPage(t *testing.T) {
	fixedSearchClock(t)
	g, _ := fakeOperations(searchReply(t, `{"results":[
 {"kind":"thread","id":12,"thread_id":12,"thread_subject":"Release","at":"2026-12-22T10:00:00Z","excerpt":"migration plan","open":"odea thread 12"}
],"joinable":[
 {"thread_id":30,"subject":"Migration review","matches":1,"join":"odea join 30 \"<why>\""},
 {"thread_id":31,"subject":"","matches":2,"join":"odea join 31 \"<why>\""}
],"next":"2026-12-22T10:00:00Z|thread|12"}`), nil)
	out, err := g.search(A{"words": grammar.List(grammar.Str("migration"))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "22/12 11:00 thread \"Release\" (#12) · migration plan → odea thread 12\n" +
		"joinable \"Migration review\" (#30) · 1 result to read once joined → odea join 30 \"<why>\"\n" +
		"joinable 31 · 2 results to read once joined → odea join 31 \"<why>\"\n" +
		"next page: --before 2026-12-22T10:00:00Z|thread|12"
	if out.Text != want {
		t.Errorf("sortie\n got %q\nwant %q", out.Text, want)
	}
}

// Several words are one query, and the next page sends its cursor back.
func TestSearchPhraseAndCursor(t *testing.T) {
	fixedSearchClock(t)
	g, seenSet := fakeOperations(searchReply(t, `{"results":[],"joinable":[]}`), nil)
	if _, err := g.search(A{
		"words":  grammar.List(grammar.Str("release"), grammar.Str("notes")),
		"before": grammar.Str("2026-12-21T08:30:00Z|document|7"),
	}, nil); err != nil {
		t.Fatal(err)
	}
	want := "/api/v3/search?q=release+notes&before=2026-12-21T08%3A30%3A00Z%7Cdocument%7C7"
	if len(*seenSet) != 1 || (*seenSet)[0].path != want {
		t.Errorf("chemin : %+v, want %s", *seenSet, want)
	}
}

func TestSearchNoResult(t *testing.T) {
	fixedSearchClock(t)
	g, _ := fakeOperations(searchReply(t, `{"results":[],"joinable":[]}`), nil)
	out, err := g.search(A{"words": grammar.List(grammar.Str("absent"))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Text != "no result" {
		t.Errorf("sortie : %q", out.Text)
	}
}

// Decisions need no word: the query is empty, and the scope and thread still
// travel.
func TestSearchDecisionsWithoutWords(t *testing.T) {
	fixedSearchClock(t)
	g, seenSet := fakeOperations(searchReply(t, `{"results":[],"joinable":[]}`), nil)
	if _, err := g.search(A{"in": grammar.Str("decisions"), "thread": grammar.Int64(12)}, nil); err != nil {
		t.Fatal(err)
	}
	if len(*seenSet) != 1 || (*seenSet)[0].path != "/api/v3/search?q=&in=decisions&thread=12" {
		t.Errorf("chemin : %+v", *seenSet)
	}
}

// Each refusal of the server comes back as it was written: its name, why and
// what to do, and nothing is printed as a result.
func TestSearchRefusals(t *testing.T) {
	fixedSearchClock(t)
	for _, c := range []struct {
		code       apiv3.RefusalCode
		why, whatT string
	}{
		{apiv3.CodeSearchQueryRequired, "The search has no word to look for.", "Give at least one word; only a search of decisions may have none."},
		{apiv3.CodeSearchTooBroad, "The search is too broad to answer in time.", "Add a word, or narrow it with --in or --thread."},
	} {
		t.Run(string(c.code), func(t *testing.T) {
			refusal := api.NewRefusal(400, wireBody{"error": string(c.code), "why": c.why, "what_to_do": c.whatT})
			g, _ := fakeOperations(nil, refusal)
			_, err := g.search(A{"in": grammar.Str("messages")}, nil)
			var ra *api.Refusal
			if !errors.As(err, &ra) || ra.ErrorName != string(c.code) {
				t.Fatalf("erreur : %v", err)
			}
			if got, want := AgoraRefusal(ra), "refusal "+string(c.code)+": "+c.why+" → "+c.whatT; got != want {
				t.Errorf("refus\n got %q\nwant %q", got, want)
			}
		})
	}
}

// Recall prints the text the server serves, as it is.
func TestRecallPrintsTheServedText(t *testing.T) {
	const served = "Thread 12 · Release\nDecisions: ship on Monday\nLast messages:\n[#41] Alice: the migration is ready"
	g, seenSet := fakeOperations(searchReply(t, `{"thread_id":12,"text":"`+strings.ReplaceAll(served, "\n", `\n`)+`","cut":[]}`), nil)
	out, err := g.recall(A{"thread": grammar.Str("12")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Text != served {
		t.Errorf("sortie\n got %q\nwant %q", out.Text, served)
	}
	if len(*seenSet) != 1 || (*seenSet)[0].method != "GET" || (*seenSet)[0].path != "/api/v3/threads/12/recall" {
		t.Errorf("appels : %+v", *seenSet)
	}
}

func TestRecallRefusalComesBackAsIs(t *testing.T) {
	refusal := api.NewRefusal(403, wireBody{"error": "access_denied", "why": "Thread 12 is closed to you.", "what_to_do": "Ask a participant to invite you."})
	g, _ := fakeOperations(nil, refusal)
	_, err := g.recall(A{"thread": grammar.Str("12")}, nil)
	var ra *api.Refusal
	if !errors.As(err, &ra) || AgoraRefusal(ra) != "refusal access_denied: Thread 12 is closed to you. → Ask a participant to invite you." {
		t.Errorf("erreur : %v", err)
	}
}

// `odea decisions` keeps its lines; the pointer to the search is its one
// added line.
func TestDecisionsPointsToSearch(t *testing.T) {
	fixedSearchClock(t)
	g, _ := fakeOperations(searchReply(t, `{"has_more":false,"items":[{"id":3,"created_at":"2026-12-22T10:00:00Z","author":null,"kind":"decision","said_by_human":false,"text":"ship","thread_id":88}],"next_cursor":null,"total":1}`), nil)
	out, err := g.decisions(A{"thread": grammar.Int64(88)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "#3 22/12 11:00 Odea : ship\nsearch: odea search --in decisions --thread 88"
	if out.Text != want {
		t.Errorf("sortie\n got %q\nwant %q", out.Text, want)
	}
}

func TestDecisionsEmptyPointsToSearch(t *testing.T) {
	fixedSearchClock(t)
	g, _ := fakeOperations(searchReply(t, `{"has_more":false,"items":[],"next_cursor":null,"total":0}`), nil)
	out, err := g.decisions(A{"thread": grammar.Int64(88)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "no decision\nsearch: odea search --in decisions --thread 88"; out.Text != want {
		t.Errorf("sortie : %q, want %q", out.Text, want)
	}
}

// An automatic answer whose long question cuts the excerpt before the wording:
// the line says so itself, before the command that opens it.
func TestSearchAutomaticAnswerSaysSoWhenTheExcerptIsCut(t *testing.T) {
	fixedSearchClock(t)
	g, _ := fakeOperations(searchReply(t, `{"results":[
 {"kind":"decision","id":9,"thread_id":12,"thread_subject":"Release","at":"2026-12-22T10:00:00Z","excerpt":"Which storage layer should the search index use for the migration …","open":"odea show-request 9","automatic":true}
],"joinable":[]}`), nil)
	out, err := g.search(A{"in": grammar.Str("decisions")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "22/12 11:00 decision \"Release\" (#12) · Which storage layer should the search index use for the migration … · " +
		"Automatic answer (sent by Odea, not typed by the human) → odea show-request 9"
	if out.Text != want {
		t.Errorf("sortie\n got %q\nwant %q", out.Text, want)
	}
}

// An excerpt that already shows the wording is not given it twice.
func TestSearchAutomaticAnswerNotRepeatedWhenTheExcerptShowsIt(t *testing.T) {
	fixedSearchClock(t)
	g, _ := fakeOperations(searchReply(t, `{"results":[
 {"kind":"decision","id":9,"thread_id":12,"thread_subject":"Release","at":"2026-12-22T10:00:00Z","excerpt":"Which storage? → Automatic answer (sent by Odea, not typed by the human): Keep the table","open":"odea show-request 9","automatic":true}
],"joinable":[]}`), nil)
	out, err := g.search(A{"in": grammar.Str("decisions")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "22/12 11:00 decision \"Release\" (#12) · Which storage? → Automatic answer (sent by Odea, not typed by the human): Keep the table → odea show-request 9"
	if out.Text != want {
		t.Errorf("sortie\n got %q\nwant %q", out.Text, want)
	}
	if n := strings.Count(out.Text, automaticMark); n != 1 {
		t.Errorf("the wording appears %d times, want once", n)
	}
}

// A decision the person answered is written as before: no mention.
func TestSearchPersonAnswerHasNoAutomaticMention(t *testing.T) {
	fixedSearchClock(t)
	g, _ := fakeOperations(searchReply(t, `{"results":[
 {"kind":"decision","id":9,"thread_id":12,"thread_subject":"Release","at":"2026-12-22T10:00:00Z","excerpt":"Which storage? → Keep the table","open":"odea show-request 9"}
],"joinable":[]}`), nil)
	out, err := g.search(A{"in": grammar.Str("decisions")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "22/12 11:00 decision \"Release\" (#12) · Which storage? → Keep the table → odea show-request 9"
	if out.Text != want {
		t.Errorf("sortie\n got %q\nwant %q", out.Text, want)
	}
}

// `odea decisions` shows a decision said by the human in full: a long answer
// whose end says the opposite of its start must reach the agent whole, not
// clipped after the first wording (GH #2118).
func TestDecisionsShowsHumanAnswerInFull(t *testing.T) {
	fixedSearchClock(t)
	longDecision := strings.Repeat("At first sight option A looks right. ", 10) +
		"After sleeping on it, finally choose option B instead."
	g, _ := fakeOperations(searchReply(t, `{"has_more":false,"items":[{"id":3,"created_at":"2026-12-22T10:00:00Z","author":null,"kind":"decision","said_by_human":true,"said_by":{"name":"Louis"},"text":"`+longDecision+`","thread_id":88}],"next_cursor":null,"total":1}`), nil)
	out, err := g.decisions(A{"thread": grammar.Int64(88)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "finally choose option B instead.") {
		t.Errorf("decision clipped, tail missing from output:\n%s", out.Text)
	}
}
