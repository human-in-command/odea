package apiv3

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMemoryClosedLists(t *testing.T) {
	t.Parallel()
	for _, s := range AllMemorySearchScopes() {
		if !s.Valid() {
			t.Errorf("MemorySearchScope(%q) invalid", s)
		}
	}
	for _, k := range AllMemoryResultKinds() {
		if !k.Valid() {
			t.Errorf("MemoryResultKind(%q) invalid", k)
		}
	}
	for _, s := range AllMemoryDecisionSources() {
		if !s.Valid() {
			t.Errorf("MemoryDecisionSource(%q) invalid", s)
		}
	}
	for _, b := range AllMemoryRecallBlocks() {
		if !b.Valid() {
			t.Errorf("MemoryRecallBlock(%q) invalid", b)
		}
	}
	if MemorySearchScope("").Valid() || MemorySearchScope("files").Valid() {
		t.Error("an empty or unknown scope must be invalid")
	}
	if MemoryResultKind("file").Valid() || MemoryDecisionSource("guess").Valid() || MemoryRecallBlock("notes").Valid() {
		t.Error("unknown values must be invalid")
	}
}

func TestMemoryRefusalCodesAreSnakeCase(t *testing.T) {
	t.Parallel()
	for _, code := range []RefusalCode{CodeSearchQueryRequired, CodeSearchTooBroad} {
		s := string(code)
		if s == "" || s != strings.ToLower(s) || strings.ContainsAny(s, " -") {
			t.Errorf("refusal code %q is not lowercase snake_case", s)
		}
	}
}

func TestMemorySearchResponseEncodesEmptyListsAsArrays(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(MemorySearchResponse{Results: []MemorySearchResult{}, Joinable: []MemoryJoinableThread{}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(raw), `{"results":[],"joinable":[]}`; got != want {
		t.Fatalf("encoded = %s, want %s", got, want)
	}
}

func TestMemoryPathsAreAPIv3Paths(t *testing.T) {
	t.Parallel()
	for _, p := range []string{MemorySearchPath, MemoryRecallPath} {
		if !strings.HasPrefix(p, "/api/v3/") || strings.ContainsAny(p, " ?#") {
			t.Errorf("path %q", p)
		}
	}
	if !strings.Contains(MemoryRecallPath, "{thread_id}") {
		t.Errorf("recall path %q names no thread", MemoryRecallPath)
	}
}

func TestMemorySearchResultDecisionFieldsAreOptional(t *testing.T) {
	t.Parallel()
	base := MemorySearchResult{Kind: MemoryResultKindMessage, ID: 5, ThreadID: 7, At: "t", Excerpt: "e", Open: "o"}
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(raw), `{"kind":"message","id":5,"thread_id":7,"thread_subject":"","at":"t","excerpt":"e","open":"o"}`; got != want {
		t.Errorf("a non-decision result = %s, want %s: the new keys must be omitted", got, want)
	}
	d := MemorySearchResult{Kind: MemoryResultKindDecision, ID: 9, ThreadID: 7, At: "t", Excerpt: "e", Open: "o",
		Question: "q", Answer: "a\nb", AnswerText: "w", Automatic: true}
	raw, err = json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"question":"q","answer":"a\nb","answer_text":"w","automatic":true}`) {
		t.Errorf("a decision result = %s, want the four keys", raw)
	}
}
