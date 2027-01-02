package postgres_test

import (
	"errors"
	"maps"
	"slices"
	"testing"

	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
)

func TestStructureHistoryAndDocumentTitlesPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	author := bench.declare("aaaaa")
	thread := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, bench.claude, bench.user)
	rules := bench.id(`INSERT INTO decks (thread_id, title, owner_agent) VALUES ($1, 'Rules', $2) RETURNING id`, thread, bench.claude)
	structure := bench.create(supportPlan(""), nil)
	if _, err := bench.structures.AddStructureVersion(ctx, bench.user, domain.StructureVersion{
		StructureID: structure, Name: "Support", Purpose: "Sorts requests", Plan: supportPlan(""), Reason: "Sort first", AuthorSessionID: &author, CreatedAt: bench.now,
	}); err != nil {
		t.Fatalf("add version 2: %v", err)
	}
	if err := bench.structures.ValidateStructureVersion(ctx, bench.user, structure, 1, bench.now); err != nil {
		t.Fatalf("validate version 1: %v", err)
	}

	history, err := bench.structures.ListStructureHistory(ctx, bench.user, structure)
	if err != nil || len(history) != 2 {
		t.Fatalf("history = %+v, %v", history, err)
	}
	last, first := history[0], history[1]
	if last.Number != 2 || last.State != domain.StructureVersionDraft || last.Reason != "Sort first" || last.Author == nil ||
		last.Author.SessionID != author || last.Author.SessionCode != "aaaaa" || last.Author.Agent == "" {
		t.Errorf("version 2 = %+v, %+v", last, last.Author)
	}
	if first.Number != 1 || first.State != domain.StructureVersionValidated || first.ValidatedAt == nil || first.Author != nil || first.Reason != "First draft" {
		t.Errorf("version 1 = %+v", first)
	}
	if _, err := bench.structures.ListStructureHistory(ctx, bench.stranger, structure); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("history as another user: %v, want not found", err)
	}
	if err := bench.structures.LockStructure(ctx, bench.stranger, structure); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("lock as another user: %v, want not found", err)
	}

	for reader, want := range map[int64]map[int64]string{bench.user: {rules: "Rules"}, bench.stranger: {}} {
		titles, err := bench.structures.ReadableDocumentTitles(ctx, reader, []int64{rules, rules + 1})
		if err != nil || !maps.Equal(titles, want) {
			t.Errorf("titles for user %d = %v, %v, want %v", reader, titles, err, want)
		}
	}
	threads, err := bench.structures.ListDocumentThreads(ctx, []int64{rules, rules + 1})
	if err != nil || len(threads) != 1 || !slices.Equal(threads[rules], []int64{thread}) {
		t.Errorf("threads of the documents = %v, %v, want %d in %d", threads, err, rules, thread)
	}
}

func TestTwoSavesOnTheSameVersionKeepOnePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	structure := bench.create(supportPlan(""), nil)
	service := bench.service()
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	answers := make(chan error, 2)
	for _, purpose := range []string{"Sorts requests", "Greets everyone"} {
		go func() {
			_, err := service.Save(ctx, owner, structure, 1, structuresapp.Draft{Name: "Support", Purpose: purpose, Plan: supportPlan("")}, false)
			answers <- err
		}()
	}
	var kept, refused int
	for range 2 {
		switch err := <-answers; {
		case err == nil:
			kept++
		case errors.Is(err, domain.ErrConflict):
			refused++
		default:
			t.Errorf("save: %v", err)
		}
	}
	record, err := bench.structures.GetStructure(ctx, bench.user, structure)
	if kept != 1 || refused != 1 || err != nil || record.LastVersion != 2 {
		t.Errorf("kept %d, refused %d, last version %d, %v", kept, refused, record.LastVersion, err)
	}
}
