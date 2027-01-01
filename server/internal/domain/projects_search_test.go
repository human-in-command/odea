package domain

import (
	"slices"
	"testing"
)

func TestSearchTokens(t *testing.T) {
	t.Parallel()
	got := searchTokens("C æon 日 日本語 .Dot under_score x-y ١٢ Straße हिन्दी தமிழ் ค้นหา Bu\u0308cher")
	want := []string{"aeon", "日本語", "dot", "under_score", "x-y", "١٢", "strasse", "हिन्दी", "தமிழ்", "ค้นหา", "bucher"}
	if !slices.Equal(got, want) {
		t.Fatalf("searchTokens = %q, want %q", got, want)
	}
}

func TestScoreRepositoryQuery(t *testing.T) {
	t.Parallel()
	sheet := &RepositorySheetVersion{
		Title:   "Billing Core",
		Mission: "Invoice generation and ledger settlement",
	}
	cases := []struct {
		name        string
		displayName string
		sheet       *RepositorySheetVersion
		query       string
		want        int
	}{
		{"cyrillic", "Поиск файлов", nil, "поиск", 16},
		{"cyrillic miss", "billing", nil, "поиск", 0},
		{"japanese", "検索結果", nil, "検索", 16},
		{"japanese miss", "billing", nil, "検索", 0},
		{"arabic digits", "files ١٢", nil, "١٢", 16},
		{"arabic digits miss", "files 12", nil, "١٢", 0},
		{"oe in name", "cœur service", nil, "COEUR", 16},
		{"oe in query", "coeur service", nil, "CŒUR", 16},
		{"ae in name", "Æon service", nil, "aeon", 16},
		{"ae in query", "aeon service", nil, "æon", 16},
		{"sharp s", "Größe service", nil, "grosse", 16},
		{"sharp s in query", "grosse service", nil, "Größe", 16},
		{"folded miss", "billing", nil, "cœur", 0},
		{"single latin", "compiler", nil, " C ", 16},
		{"single latin miss", "budget", nil, "C", 0},
		{"single japanese", "日報", nil, "日", 16},
		{"single japanese miss", "budget", nil, "日", 0},
		{"single cyrillic", "Письмо", nil, "П", 16},
		{"single cyrillic miss", "budget", nil, "П", 0},
		{"single exact", "C", nil, "C", 31},
		{"punctuation", "note?", nil, "?", 16},
		{"punctuation miss", "budget", nil, "?", 0},
		{"short words", "Plan A B", nil, "A B", 16},
		{"short words miss", "Plan A/B", nil, "A B", 0},
		{"empty", "billing", nil, "", 1},
		{"spaces", "budget", nil, " \t ", 1},
		{"english", "org/billing-core", sheet, "billing", 36},
		{"english basename", "org/billing-core", sheet, "billing-core", 31},
		{"english path", "org/billing-core", sheet, "org/billing-core", 35},
		{"english separate words", "org/billing-core", sheet, "Invoice Ledger", 8},
		{"english short word ignored", "org/billing-core", sheet, "a billing", 9},
		{"english missing word", "org/billing-core", sheet, "billing absent", 0},
		{"accent", "Bücher service", nil, "bucher", 16},
		{"hindi mixed", "backup हिन्दी service", nil, "backup हिन्दी", 20},
		{"hindi mixed miss", "backup service", nil, "backup हिन्दी", 0},
		{"thai", "ค้นหา service", nil, "ค้นหา", 16},
		{"thai partial miss", "นหา service", nil, "ค้นหา", 0},
		{"separate accent in query", "Bücher service", nil, "Bu\u0308cher", 16},
		{"separate accent in name", "Bu\u0308cher service", nil, "Bücher", 16},
		{"only combining accent", "billing", nil, "\u0308", 0},
		{"only separated accents", "billing service", nil, "\u0308 \u0300", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ScoreRepositoryQuery(tc.displayName, tc.sheet, tc.query); got != tc.want {
				t.Fatalf("ScoreRepositoryQuery(%q, %q) = %d, want %d", tc.displayName, tc.query, got, tc.want)
			}
		})
	}
}

func TestRankWhoHandlesInternational(t *testing.T) {
	t.Parallel()
	entries := []RepoSearchEntry{
		{RepositoryID: 1, DisplayName: "search", Title: "検索", Mission: "更新", Status: "active"},
		{RepositoryID: 2, DisplayName: "backup", Mission: "更新", Status: "active"},
		{RepositoryID: 3, DisplayName: "old", Title: "検索 更新", Status: "archived"},
		{RepositoryID: 4, DisplayName: "other", Mission: "files", Status: "active"},
	}
	results := RankWhoHandles(entries, "検索 更新").Results
	if len(results) != 2 || results[0].RepositoryID != 1 || results[0].Score != 9 ||
		results[1].RepositoryID != 2 || results[1].Score != 4 {
		t.Fatalf("unexpected results: %+v", results)
	}
	if got := RankWhoHandles([]RepoSearchEntry{{RepositoryID: 1, Title: "Billing service", Status: "active"}}, "\u0308 \u0300").Results; len(got) != 0 {
		t.Fatalf("accent-only topic matched: %+v", got)
	}
}
