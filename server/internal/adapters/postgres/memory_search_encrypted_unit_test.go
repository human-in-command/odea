package postgres

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

func TestBuildSearchMarkLookupsAndPredicateSQL(t *testing.T) {
	t.Parallel()

	ring, err := domain.NewSecretKeyRing("v2", bytes.Repeat([]byte{0x22}, domain.SecretKeySizeBytes))
	if err != nil {
		t.Fatalf("NewSecretKeyRing: %v", err)
	}
	if err := ring.AddKey("v1", bytes.Repeat([]byte{0x11}, domain.SecretKeySizeBytes), false); err != nil {
		t.Fatalf("AddKey: %v", err)
	}
	q, ref := domain.BuildMemorySearchQuery(domain.MemorySearchInput{Text: "zebra"})
	if ref != nil {
		t.Fatalf("BuildMemorySearchQuery: %s", ref.Why)
	}

	lookups, err := buildSearchMarkLookups(ring, []searchTenantScope{{ownerUserID: 7}, {teamID: 3}}, q.Terms)
	if err != nil {
		t.Fatalf("buildSearchMarkLookups: %v", err)
	}
	if len(lookups) != 4 {
		t.Fatalf("len(lookups) = %d, want 4 (2 scopes x 2 keys)", len(lookups))
	}
	if lookups[0].keyID != "v1" || lookups[1].keyID != "v2" {
		t.Fatalf("keys must be sorted deterministically: %+v", lookups)
	}
	if slices.Equal(lookups[0].marks, lookups[1].marks) || slices.Equal(lookups[0].marks, lookups[2].marks) {
		t.Fatalf("marks must differ across keys and scopes: %+v", lookups)
	}

	pred := searchMarkPredicateSQL("m.content_key_id", "m.search_marks", "s.owner_user_id", "s.team_id", 7, len(lookups))
	args := searchMarkLookupArgs(lookups)
	if len(args) != 16 {
		t.Fatalf("len(args) = %d, want 16", len(args))
	}
	for _, want := range []string{"m.content_key_id IS NOT NULL", "m.search_marks IS NOT NULL", "$7::text", "$10::bigint[]", "$19::text", "$22::bigint[]"} {
		if !strings.Contains(pred, want) {
			t.Errorf("predicate missing %q:\n%s", want, pred)
		}
	}

	decSQL, decArgs := memoryEncryptedDecisionsQuery(memoryports.DecisionFilter{
		ViewerUserID: 7,
		ThreadID:     42,
		Limit:        50,
	}, lookups[:2], 64)
	if len(decArgs) != 2+8+2 {
		t.Fatalf("len(decArgs) = %d, want 12", len(decArgs))
	}
	if !strings.Contains(decSQL, "$3::text") || !strings.Contains(decSQL, "$10::bigint[]") || !strings.Contains(decSQL, "c.thread_id = $11") || !strings.Contains(decSQL, "LIMIT $12") {
		t.Errorf("unexpected encrypted decisions SQL:\n%s", decSQL)
	}
}

func TestMergeMemoryMatchesAndDecisionRecords(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	plain := []domain.MemoryMatch{
		{Kind: domain.MemoryResultKindDocument, ID: 10, At: base.Add(3 * time.Minute), Title: "Doc", Text: ""},
		{Kind: domain.MemoryResultKindMessage, ID: 1, At: base.Add(1 * time.Minute), Text: "plain"},
	}
	encrypted := []domain.MemoryMatch{
		{Kind: domain.MemoryResultKindDocument, ID: 10, At: base.Add(3 * time.Minute), Title: "Doc", Text: "encrypted block"},
		{Kind: domain.MemoryResultKindMessage, ID: 2, At: base.Add(2 * time.Minute), Text: "enc"},
	}

	got := mergeMemoryMatches(plain, encrypted, 3)
	if len(got) != 3 || got[0].ID != 10 || got[0].Text != "encrypted block" || got[1].ID != 2 || got[2].ID != 1 {
		t.Fatalf("mergeMemoryMatches = %+v", got)
	}

	t1, t2, t3 := base.Add(time.Minute), base.Add(2*time.Minute), base.Add(3*time.Minute)
	plainDec := []memoryports.DecisionRecord{
		{Register: &domain.MemoryRegisterEntry{ID: 1, At: t1}},
	}
	encDec := []memoryports.DecisionRecord{
		{Card: &domain.MemoryCard{MessageID: 3, AnsweredAt: &t3}},
		{Register: &domain.MemoryRegisterEntry{ID: 2, At: t2}},
	}
	mergedDec := mergeDecisionRecords(plainDec, encDec, 2)
	if len(mergedDec) != 2 || mergedDec[0].Card == nil || mergedDec[0].Card.MessageID != 3 || mergedDec[1].Register == nil || mergedDec[1].Register.ID != 2 {
		t.Fatalf("mergeDecisionRecords = %+v", mergedDec)
	}
}

func TestAppendVerifiedDecisionsFiltersFalsePositivesAndUnchosenOptions(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	t1, t2, t3 := base.Add(time.Minute), base.Add(2*time.Minute), base.Add(3*time.Minute)
	batch := []memoryports.DecisionRecord{
		{Card: &domain.MemoryCard{MessageID: 3, Question: "Store?", Options: []string{"postgres", "sqlite"}, AnswerOptions: []int{0}, AnsweredAt: &t3}},
		{Register: &domain.MemoryRegisterEntry{ID: 2, Text: "Keep postgres encrypted", At: t2}},
		{Register: &domain.MemoryRegisterEntry{ID: 1, Text: "elephant collision", At: t1}},
	}
	qPg, ref := domain.BuildMemorySearchQuery(domain.MemorySearchInput{Text: "postgres"})
	if ref != nil {
		t.Fatalf("BuildMemorySearchQuery(postgres): %s", ref.Why)
	}
	got, reached, err := appendVerifiedDecisions(context.Background(), batch, qPg.Terms, nil, 10)
	if err != nil || reached || len(got) != 2 || got[0].Card == nil || got[0].Card.MessageID != 3 || got[1].Register == nil || got[1].Register.ID != 2 {
		t.Fatalf("appendVerifiedDecisions(postgres) = (%+v, %v, %v)", got, reached, err)
	}

	qSqlite, ref := domain.BuildMemorySearchQuery(domain.MemorySearchInput{Text: "sqlite"})
	if ref != nil {
		t.Fatalf("BuildMemorySearchQuery(sqlite): %s", ref.Why)
	}
	gotSqlite, reachedSqlite, err := appendVerifiedDecisions(context.Background(), batch, qSqlite.Terms, nil, 10)
	if err != nil || reachedSqlite || len(gotSqlite) != 0 {
		t.Fatalf("appendVerifiedDecisions(sqlite) = (%+v, %v, %v), want empty", gotSqlite, reachedSqlite, err)
	}
}
