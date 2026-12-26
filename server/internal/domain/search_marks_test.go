package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func marksContainAll(haystack, needles []int64) bool {
	for _, n := range needles {
		if _, ok := slices.BinarySearch(haystack, n); !ok {
			return false
		}
	}
	return true
}

func TestSearchMarksNormalizationPrefixesAndIdentifiers(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := OwnerSearchMarkScope(7)

	pathText := "Regarde a/b.go, puis `server/internal/app/memory/search.go`."
	identText := "La colonne session_id manque — Le ZÈBRA est là, API prête."

	pathMarks, err := SearchMarks(ring, scope, pathText)
	if err != nil {
		t.Fatalf("SearchMarks(path): %v", err)
	}
	identMarks, err := SearchMarks(ring, scope, identText)
	if err != nil {
		t.Fatalf("SearchMarks(ident): %v", err)
	}

	if !slices.IsSorted(pathMarks) || !slices.IsSorted(identMarks) {
		t.Fatal("SearchMarks must return sorted slices")
	}

	for query, want := range map[string]bool{
		"a/b.go":                               true,
		"server/internal/app/memory/search.go": true,
		"regarde":                              true,
		"rega":                                 true,
		"reg":                                  false,
		"zebra":                                false,
	} {
		q := mustMemoryQuery(t, MemorySearchInput{Text: query})
		qMarks, err := QuerySearchMarks(ring, "v1", scope, q.Terms)
		if err != nil {
			t.Fatalf("QuerySearchMarks(%q): %v", query, err)
		}
		got := marksContainAll(pathMarks, qMarks) && MatchMemorySearchTerms(pathText, q.Terms)
		if got != want {
			t.Errorf("path query %q: got %v, want %v", query, got, want)
		}
	}

	for query, want := range map[string]bool{
		"zebra":                true,
		"ZÈBRA":                true,
		"zebr":                 true,
		"zeb":                  false,
		"api":                  true,
		"apis":                 false,
		"session_id":           true,
		"colon":                true,
		"colonnes":             false,
		`"colon"`:              false,
		`"colonne"`:            true,
		`"colonne session_id"`: true,
		`"session colonne"`:    false,
		"prete":                true,
		"prête":                true,
	} {
		q := mustMemoryQuery(t, MemorySearchInput{Text: query})
		qMarks, err := QuerySearchMarks(ring, "v1", scope, q.Terms)
		if err != nil {
			t.Fatalf("QuerySearchMarks(%q): %v", query, err)
		}
		got := marksContainAll(identMarks, qMarks) && MatchMemorySearchTerms(identText, q.Terms)
		if got != want {
			t.Errorf("ident query %q: got %v, want %v", query, got, want)
		}
	}

	compoundMarks, err := SearchMarks(ring, scope, "session_id")
	if err != nil {
		t.Fatalf("SearchMarks(session_id): %v", err)
	}
	splitMarks, err := SearchMarks(ring, scope, "session id")
	if err != nil {
		t.Fatalf("SearchMarks(session id): %v", err)
	}
	if len(compoundMarks) != len(splitMarks)+1 {
		t.Errorf("whole identifier must add one dedicated compound mark: got %d vs %d", len(compoundMarks), len(splitMarks))
	}

	pathOnlyMarks, err := SearchMarks(ring, scope, "a/b.go")
	if err != nil {
		t.Fatalf("SearchMarks(a/b.go): %v", err)
	}
	pathSplitMarks, err := SearchMarks(ring, scope, "a b go")
	if err != nil {
		t.Fatalf("SearchMarks(a b go): %v", err)
	}
	if len(pathOnlyMarks) != len(pathSplitMarks)+1 {
		t.Errorf("whole path must add one dedicated compound mark: got %d vs %d", len(pathOnlyMarks), len(pathSplitMarks))
	}
}

func TestSearchMarksSeparatePerOwnerTeamAndKey(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v2", testKeyB, "v1:"+testKeyA)
	const word = "architecture"

	owner1V2, err := SearchMarksWithKey(ring, "v2", OwnerSearchMarkScope(1), word)
	if err != nil {
		t.Fatalf("owner1 v2: %v", err)
	}
	owner2V2, err := SearchMarksWithKey(ring, "v2", OwnerSearchMarkScope(2), word)
	if err != nil {
		t.Fatalf("owner2 v2: %v", err)
	}
	team1V2, err := SearchMarksWithKey(ring, "v2", TeamSearchMarkScope(1), word)
	if err != nil {
		t.Fatalf("team1 v2: %v", err)
	}
	team2V2, err := SearchMarksWithKey(ring, "v2", TeamSearchMarkScope(2), word)
	if err != nil {
		t.Fatalf("team2 v2: %v", err)
	}
	owner1V1, err := SearchMarksWithKey(ring, "v1", OwnerSearchMarkScope(1), word)
	if err != nil {
		t.Fatalf("owner1 v1: %v", err)
	}

	sets := map[string][]int64{
		"owner1:v2": owner1V2,
		"owner2:v2": owner2V2,
		"team1:v2":  team1V2,
		"team2:v2":  team2V2,
		"owner1:v1": owner1V1,
	}
	for nameA, a := range sets {
		if len(a) == 0 {
			t.Fatalf("%s produced no marks", nameA)
		}
		for nameB, b := range sets {
			if nameA >= nameB {
				continue
			}
			for _, m := range a {
				if _, overlap := slices.BinarySearch(b, m); overlap {
					t.Errorf("%s and %s share mark %d for %q", nameA, nameB, m, word)
				}
			}
		}
	}
}

func TestSearchMarksCollisionAndExactPhraseRejectedOnPlaintext(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := OwnerSearchMarkScope(3)

	zebraQuery := mustMemoryQuery(t, MemorySearchInput{Text: "zebra"})
	zebraMarks, err := QuerySearchMarks(ring, "v1", scope, zebraQuery.Terms)
	if err != nil {
		t.Fatalf("QuerySearchMarks: %v", err)
	}
	collidingRowMarks, err := SearchMarks(ring, scope, "elephant")
	if err != nil {
		t.Fatalf("SearchMarks: %v", err)
	}
	collidingRowMarks = compactSortedMarks(append(collidingRowMarks, zebraMarks...))

	if !marksContainAll(collidingRowMarks, zebraMarks) {
		t.Fatal("test fixture must simulate a mark collision")
	}
	if MatchMemorySearchTerms("elephant", zebraQuery.Terms) {
		t.Fatal("colliding mark must be rejected after decryption")
	}

	phraseQuery := mustMemoryQuery(t, MemorySearchInput{Text: `"alpha beta"`})
	phraseMarks, err := QuerySearchMarks(ring, "v1", scope, phraseQuery.Terms)
	if err != nil {
		t.Fatalf("QuerySearchMarks(phrase): %v", err)
	}
	wrongOrder := "beta then alpha"
	wrongOrderMarks, err := SearchMarks(ring, scope, wrongOrder)
	if err != nil {
		t.Fatalf("SearchMarks(wrongOrder): %v", err)
	}
	if !marksContainAll(wrongOrderMarks, phraseMarks) {
		t.Fatal("wrong-order text must be a candidate from word marks")
	}
	if MatchMemorySearchTerms(wrongOrder, phraseQuery.Terms) {
		t.Fatal("exact phrase must reject wrong word order")
	}
	if !MatchMemorySearchTerms("prefix alpha beta suffix", phraseQuery.Terms) {
		t.Fatal("exact phrase must match adjacent words in order")
	}
}

func TestSearchMarksKeyRotationAndValidation(t *testing.T) {
	t.Parallel()

	ringV1 := testKeyRing(t, "v1", testKeyA, "")
	ringV2 := testKeyRing(t, "v2", testKeyB, "v1:"+testKeyA)
	scope := OwnerSearchMarkScope(11)

	oldRowMarks, err := SearchMarks(ringV1, scope, "deploy release")
	if err != nil {
		t.Fatalf("SearchMarks(v1): %v", err)
	}
	newRowMarks, err := SearchMarks(ringV2, scope, "deploy hotfix")
	if err != nil {
		t.Fatalf("SearchMarks(v2): %v", err)
	}

	q := mustMemoryQuery(t, MemorySearchInput{Text: "deploy"})
	qV1, err := QuerySearchMarks(ringV2, "v1", scope, q.Terms)
	if err != nil {
		t.Fatalf("QuerySearchMarks(v1): %v", err)
	}
	qV2, err := QuerySearchMarks(ringV2, "v2", scope, q.Terms)
	if err != nil {
		t.Fatalf("QuerySearchMarks(v2): %v", err)
	}

	if !marksContainAll(oldRowMarks, qV1) || marksContainAll(oldRowMarks, qV2) {
		t.Fatal("old row must match only v1 query marks")
	}
	if !marksContainAll(newRowMarks, qV2) || marksContainAll(newRowMarks, qV1) {
		t.Fatal("new row must match only v2 query marks")
	}

	for name, badScope := range map[string]SearchMarkScope{
		"empty kind":    {Kind: "", ID: 1},
		"invalid kind":  {Kind: "thread", ID: 1},
		"zero id":       OwnerSearchMarkScope(0),
		"negative id":   TeamSearchMarkScope(-4),
	} {
		if _, err := SearchMarks(ringV2, badScope, "hello"); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: SearchMarks error = %v, want ErrInvalidInput", name, err)
		}
		if _, err := QuerySearchMarks(ringV2, "v2", badScope, q.Terms); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: QuerySearchMarks error = %v, want ErrInvalidInput", name, err)
		}
	}

	if _, err := SearchMarksWithKey(ringV2, "missing", scope, "hello"); err == nil {
		t.Fatal("unknown key id must fail")
	}
	if got, err := SearchMarks(ringV2, scope, "", "   ", "---"); err != nil || len(got) != 0 {
		t.Fatalf("empty/punctuation text: got (%v, %v), want nil", got, err)
	}
}

func TestSearchMarksLongWordsAndAnsweredCardText(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := OwnerSearchMarkScope(9)

	longWord := strings.Repeat("é", MemorySearchMaxWordRunes+25)
	marks, err := SearchMarks(ring, scope, longWord)
	if err != nil {
		t.Fatalf("SearchMarks(long): %v", err)
	}
	qPrefix := mustMemoryQuery(t, MemorySearchInput{Text: longWord})
	qPrefixMarks, err := QuerySearchMarks(ring, "v1", scope, qPrefix.Terms)
	if err != nil {
		t.Fatalf("QuerySearchMarks(long prefix): %v", err)
	}
	if !marksContainAll(marks, qPrefixMarks) || !MatchMemorySearchTerms(longWord, qPrefix.Terms) {
		t.Fatal("cut long word must match prefix query")
	}
	qExact := mustMemoryQuery(t, MemorySearchInput{Text: `"` + longWord + `"`})
	qExactMarks, err := QuerySearchMarks(ring, "v1", scope, qExact.Terms)
	if err != nil {
		t.Fatalf("QuerySearchMarks(long exact): %v", err)
	}
	if !marksContainAll(marks, qExactMarks) || !MatchMemorySearchTerms(longWord, qExact.Terms) {
		t.Fatal("cut long word must match quoted exact query")
	}

	cardText := AnsweredCardSearchText("Which store?", "for now", []string{"postgres", "sqlite"}, []int{0})
	if !MatchMemorySearchTerms(cardText, mustMemoryQuery(t, MemorySearchInput{Text: "postgres"}).Terms) {
		t.Errorf("card text %q must match chosen option", cardText)
	}
	if MatchMemorySearchTerms(cardText, mustMemoryQuery(t, MemorySearchInput{Text: "sqlite"}).Terms) {
		t.Errorf("card text %q must not match unchosen option", cardText)
	}
}

func BenchmarkSearchMarksGeneratedCorpus(b *testing.B) {
	ring, err := NewSecretKeyRingFromHex("v1", testKeyA)
	if err != nil {
		b.Fatalf("ring: %v", err)
	}
	scope := OwnerSearchMarkScope(1)
	corpus := make([]string, 1000)
	for i := range corpus {
		corpus[i] = fmt.Sprintf(
			"Review PR #%d on server/internal/adapters/postgres/memory_search_repo.go: update session_id handling and verify relève metrics for worker-%04d in production.",
			1000+i, i,
		)
	}

	var totalMarks int64
	b.ResetTimer()
	for b.Loop() {
		totalMarks = 0
		for _, msg := range corpus {
			marks, err := SearchMarks(ring, scope, msg)
			if err != nil {
				b.Fatalf("SearchMarks: %v", err)
			}
			totalMarks += int64(len(marks))
		}
	}
	b.ReportMetric(float64(totalMarks)/float64(len(corpus)), "marks/msg")
	b.ReportMetric(float64(totalMarks*8)/float64(len(corpus)), "raw_B/msg")
}
