package postgres_test

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/server/internal/testpg"
)

type structureBench struct {
	*lineageSeed
	structures *postgres.StructureRepo
	crews      *postgres.CrewRepo
	stranger   int64
	ring       domain.SecretKeyRing
}

func newStructureBench(t *testing.T, ring domain.SecretKeyRing) (context.Context, *structureBench) {
	t.Helper()
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	seed := newLineageSeed(t, ctx, pool)
	return ctx, &structureBench{
		lineageSeed: seed,
		structures:  postgres.NewStructureRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring),
		crews:       postgres.NewCrewRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring),
		stranger:    seed.id(`INSERT INTO users (login, display_name, email) VALUES ('bob', 'Bob', 'bob@example.test') RETURNING id`),
		ring:        ring,
	}
}

func supportPlan(brief string) domain.StructurePlan {
	return domain.StructurePlan{
		Seats: []domain.Seat{{
			Key: "desk", Name: "Front desk", Brief: brief, Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert},
			HeldBy: domain.PlanCount{Unlimited: true}, QuestionsOwner: true,
			AnswerWithin: domain.SeatAnswerWithinDefault, SessionsEnd: domain.SeatSessionEndsWhenStopped,
		}},
		Threads: []domain.PlanThread{{
			Key: "daily", Name: "Day to day", Goal: "Follow the work of {name}",
			Participants: []domain.PlanParticipant{
				{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent},
				{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent, WokenByAll: true},
			},
			Documents: []domain.PlanDocumentKey{"rules"},
			End:       domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever},
		}},
	}
}

func (bench *structureBench) create(plan domain.StructurePlan, documents map[domain.PlanDocumentKey]int64) int64 {
	bench.t.Helper()
	id, err := bench.structures.CreateStructure(bench.ctx, domain.StructureRecord{
		OwnerUserID: bench.user, CreatedAt: bench.now,
		Layout: domain.StructureLayout{Seats: map[domain.SeatKey]domain.SheetPosition{"desk": {X: 10, Y: 20.5}}},
	}, domain.StructureVersion{
		Name: "Support", Purpose: "Answers customers", Plan: plan, Documents: documents, Reason: "First draft", CreatedAt: bench.now,
	})
	if err != nil {
		bench.t.Fatalf("create a structure: %v", err)
	}
	return id
}

func (bench *structureBench) declare(code string) int64 {
	bench.t.Helper()
	created, err := postgres.NewSessionRepo(bench.pool).CreateSession(bench.ctx, domain.Session{
		AgentID: bench.claude, Code: code, Adapter: "claude-code", WakeMode: domain.WakeModePush,
		StartedAt: bench.now, LastSeenAt: bench.now,
	})
	if err != nil {
		bench.t.Fatalf("declare %s: %v", code, err)
	}
	return created.ID
}

func (bench *structureBench) handOver(pred, succ int64) {
	bench.t.Helper()
	handoffs := postgres.NewOrchestrationRepo(bench.pool)
	due := bench.now.Add(time.Hour)
	request, err := handoffs.CreateHandoff(bench.ctx, domain.Handoff{
		SessionID: pred, AgentID: bench.claude, State: domain.HandoffStateLaunch,
		RequesterKind: "human", RequesterHandle: "alice", OwnerUserID: &bench.user,
		HandoffNote: "note", RequestedAt: bench.now, DueAt: &due, TriggerKind: "manual",
	})
	if err != nil {
		bench.t.Fatalf("request the handoff of %d: %v", pred, err)
	}
	bench.attach(request.ID, pred, succ)
}

func (bench *structureBench) attach(handoff, pred, succ int64) {
	bench.t.Helper()
	handoffs := bench.launches()
	if err := postgres.NewTxManager(bench.pool).WithinTx(bench.ctx, func(txCtx context.Context) error {
		done, _, err := handoffs.CompleteHandoffAttachment(txCtx, handoff, pred, bench.claude, succ, "relay", nil, bench.now)
		if err == nil && !done {
			err = errors.New("the handoff did not complete")
		}
		return err
	}); err != nil {
		bench.t.Fatalf("hand %d over to %d: %v", pred, succ, err)
	}
}

func TestStructureVersionsPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	author := bench.declare("aaaaa")
	thread := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, bench.claude, bench.user)
	rules := bench.id(`INSERT INTO decks (thread_id, title, owner_agent) VALUES ($1, 'Rules', $2) RETURNING id`, thread, bench.claude)
	plan := supportPlan("Greet everyone")
	structure := bench.create(plan, map[domain.PlanDocumentKey]int64{"rules": rules})

	var name, purpose, storedPlan, reason string
	if err := bench.pool.QueryRow(ctx, `SELECT name, purpose, plan, reason FROM structure_versions`).Scan(&name, &purpose, &storedPlan, &reason); err != nil {
		t.Fatalf("read the stored texts: %v", err)
	}
	for _, stored := range []string{name, purpose, storedPlan, reason} {
		for _, plain := range []string{"Support", "customers", "Greet", "draft"} {
			if strings.Contains(stored, plain) {
				t.Errorf("a stored text shows %q: %q", plain, stored)
			}
		}
	}

	second, err := bench.structures.AddStructureVersion(ctx, bench.user, domain.StructureVersion{
		StructureID: structure, Name: "Front office", Purpose: "Sorts requests", Plan: supportPlan("Greet and sort"), AuthorSessionID: &author, CreatedAt: bench.now,
	})
	if err != nil || second != 2 {
		t.Fatalf("second version = %d, %v", second, err)
	}
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now})
	if err != nil {
		t.Fatalf("create a crew on version 1: %v", err)
	}
	shown := func(moment, name, purpose string) {
		t.Helper()
		record, err := bench.structures.GetStructure(ctx, bench.user, structure)
		if err != nil || record.Name != name || record.Purpose != purpose {
			t.Errorf("%s, the structure is shown as %q, %q (%v), want %q, %q", moment, record.Name, record.Purpose, err, name, purpose)
		}
		working, err := bench.crews.GetCrew(ctx, bench.user, crew)
		if err != nil {
			t.Fatalf("%s, read the crew: %v", moment, err)
		}
		applied, err := bench.structures.GetStructureVersion(ctx, bench.user, structure, working.Version)
		if err != nil || applied.Number != 1 || applied.Name != "Support" || applied.Purpose != "Answers customers" {
			t.Errorf("%s, the crew works under %+v, %v", moment, applied, err)
		}
	}
	shown("with two drafts", "Front office", "Sorts requests")
	if err := bench.structures.ValidateStructureVersion(ctx, bench.user, structure, 2, bench.now); err != nil {
		t.Fatalf("validate version 2: %v", err)
	}
	shown("once version 2 is validated", "Front office", "Sorts requests")
	for _, number := range []int{1, 2} {
		if err := bench.structures.ValidateStructureVersion(ctx, bench.user, structure, number, bench.now); !errors.Is(err, domain.ErrConflict) {
			t.Errorf("validate version %d after version 2: %v, want a conflict", number, err)
		}
	}
	if err := bench.structures.ValidateStructureVersion(ctx, bench.user, structure, 3, bench.now); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("validate a missing version: %v", err)
	}

	moved := domain.StructureLayout{
		Seats:   map[domain.SeatKey]domain.SheetPosition{"desk": {X: -4, Y: 8}},
		Threads: map[domain.PlanThreadKey]domain.SheetPosition{"daily": {X: 1, Y: 2}},
	}
	far := domain.StructureLayout{Seats: map[domain.SeatKey]domain.SheetPosition{"desk": {X: 1e300}}}
	if err := bench.structures.SaveStructureLayout(ctx, bench.user, structure, far); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("save a position outside the sheet: %v, want invalid input", err)
	}
	if err := bench.structures.SaveStructureLayout(ctx, bench.user, structure, moved); err != nil {
		t.Fatalf("move the blocks: %v", err)
	}
	record, err := bench.structures.GetStructure(ctx, bench.user, structure)
	if err != nil {
		t.Fatalf("read the structure: %v", err)
	}
	if record.LastVersion != 2 || record.LastValidated != 2 || !reflect.DeepEqual(record.Layout, moved) {
		t.Errorf("structure = %+v", record)
	}

	versions, err := bench.structures.ListStructureVersions(ctx, bench.user, structure)
	if err != nil || len(versions) != 2 {
		t.Fatalf("versions = %+v, %v", versions, err)
	}
	draft, validated := versions[0], versions[1]
	if draft.State() != domain.StructureVersionDraft || draft.Reason != "First draft" || draft.AuthorSessionID != nil ||
		!reflect.DeepEqual(draft.Plan, plan) || !maps.Equal(draft.Documents, map[domain.PlanDocumentKey]int64{"rules": rules}) {
		t.Errorf("version 1 = %+v", draft)
	}
	if validated.State() != domain.StructureVersionValidated || validated.Reason != "" || validated.AuthorSessionID == nil ||
		*validated.AuthorSessionID != author || validated.Plan.Seats[0].Brief != "Greet and sort" || len(validated.Documents) != 0 {
		t.Errorf("version 2 = %+v", validated)
	}

	pgExec(t, ctx, bench.pool, `DELETE FROM decks WHERE id = $1`, rules)
	erased, err := bench.structures.GetStructureVersion(ctx, bench.user, structure, 1)
	if err != nil || len(erased.Documents) != 0 || !reflect.DeepEqual(erased.Plan, plan) {
		t.Errorf("version 1 after its document is erased = %+v, %v", erased, err)
	}
}

func TestDraftDoesNotRenameTheStructurePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	structure := bench.create(supportPlan(""), nil)
	shown := func(moment, name, purpose string) {
		t.Helper()
		record, err := bench.structures.GetStructure(ctx, bench.user, structure)
		if err != nil || record.Name != name || record.Purpose != purpose {
			t.Errorf("%s: shown as %q, %q (%v), want %q, %q", moment, record.Name, record.Purpose, err, name, purpose)
		}
	}
	validate := func(number int) {
		t.Helper()
		if err := bench.structures.ValidateStructureVersion(ctx, bench.user, structure, number, bench.now); err != nil {
			t.Fatalf("validate version %d: %v", number, err)
		}
	}
	validate(1)
	if _, err := bench.structures.AddStructureVersion(ctx, bench.user, domain.StructureVersion{
		StructureID: structure, Name: "Front office", Purpose: "Sorts requests", Plan: supportPlan(""), CreatedAt: bench.now,
	}); err != nil {
		t.Fatalf("add version 2: %v", err)
	}
	shown("version 2 is a draft", "Support", "Answers customers")
	validate(2)
	shown("version 2 is validated", "Front office", "Sorts requests")
	first, err := bench.structures.GetStructureVersion(ctx, bench.user, structure, 1)
	if err != nil || first.Name != "Support" || first.Purpose != "Answers customers" {
		t.Errorf("version 1 after version 2 = %+v, %v", first, err)
	}
}

func TestStructureOfAnotherUserIsNotFoundPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	structure := bench.create(supportPlan(""), nil)
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now})
	if err != nil {
		t.Fatalf("create a crew: %v", err)
	}
	session := bench.declare("aaaaa")
	hold, err := bench.crews.HoldSeat(ctx, bench.user, crew, "desk", session, domain.SeatPlacement{ByOwner: true}, bench.now)
	if err != nil {
		t.Fatalf("hold a seat: %v", err)
	}

	stranger := bench.stranger
	for name, call := range map[string]func() error{
		"read": func() error { _, err := bench.structures.GetStructure(ctx, stranger, structure); return err },
		"read a version": func() error {
			_, err := bench.structures.GetStructureVersion(ctx, stranger, structure, 1)
			return err
		},
		"list the versions": func() error { _, err := bench.structures.ListStructureVersions(ctx, stranger, structure); return err },
		"add a version": func() error {
			_, err := bench.structures.AddStructureVersion(ctx, stranger, domain.StructureVersion{StructureID: structure, CreatedAt: bench.now})
			return err
		},
		"validate": func() error {
			return bench.structures.ValidateStructureVersion(ctx, stranger, structure, 1, bench.now)
		},
		"move the blocks": func() error {
			return bench.structures.SaveStructureLayout(ctx, stranger, structure, domain.StructureLayout{})
		},
		"create a crew": func() error {
			_, err := bench.crews.CreateCrew(ctx, stranger, domain.Crew{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now})
			return err
		},
		"read a crew": func() error { _, err := bench.crews.GetCrew(ctx, stranger, crew); return err },
		"hold a seat": func() error {
			_, err := bench.crews.HoldSeat(ctx, stranger, crew, "desk", session, domain.SeatPlacement{ByOwner: true}, bench.now)
			return err
		},
		"count the holds": func() error { _, err := bench.count(stranger, crew); return err },
		"list the holds":  func() error { _, err := bench.crews.ListSeatHolds(ctx, stranger, crew); return err },
		"end a hold": func() error {
			return bench.crews.EndSeatHold(ctx, stranger, hold, domain.SeatHoldFreedByOwner, bench.now)
		},
	} {
		if err := call(); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s as another user: %v, want not found", name, err)
		}
	}
	structures, err := bench.structures.ListStructures(ctx, stranger)
	if err != nil || len(structures) != 0 {
		t.Errorf("structures of another user = %+v, %v", structures, err)
	}
	crews, err := bench.crews.ListCrews(ctx, stranger)
	if err != nil || len(crews) != 0 {
		t.Errorf("crews of another user = %+v, %v", crews, err)
	}

	action := bench.launch(bench.declare("bbbbb"))
	if _, err := bench.crews.ReserveSeat(ctx, stranger, crew, "desk", action, domain.SeatPlacement{ByOwner: true}, bench.now); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("reserve a place as another user: %v, want not found", err)
	}
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, crew, "desk", action, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Errorf("reserve a place as the owner: %v", err)
	}

	theirs := bench.id(`INSERT INTO repositories (owner_user_id, canonical_key, display_name) VALUES ($1, 'example/shop', 'shop') RETURNING id`, stranger)
	if _, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, RepositoryID: &theirs, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a crew on the repository of another user: %v, want not found", err)
	}
}

func TestStructureTextsChangeKeyPG(t *testing.T) {
	former := pgRing(t, "v1", "a1", "")
	next := pgRing(t, "v2", "b2", "v1:"+strings.Repeat("a1", 32))
	ctx, bench := newStructureBench(t, former)
	plan := supportPlan("Greet everyone")
	structure := bench.create(plan, nil)
	if _, err := bench.structures.AddStructureVersion(ctx, bench.user, domain.StructureVersion{StructureID: structure, Name: "Support", Purpose: "Answers customers", Plan: plan, CreatedAt: bench.now}); err != nil {
		t.Fatalf("add a version without a reason: %v", err)
	}
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewBlocks, CreatedAt: bench.now})
	if err != nil {
		t.Fatalf("create a crew: %v", err)
	}
	for _, reason := range []string{"", "Opening"} {
		if _, err := bench.crews.RecordStructureChange(ctx, bench.user, domain.StructureChangeRecord{
			StructureID: structure, Version: 1, Gesture: domain.CrewChangeValidate, State: domain.StructureChangeApplied, Reason: reason, CreatedAt: bench.now,
		}); err != nil {
			t.Fatalf("record a change: %v", err)
		}
	}

	asked, err := bench.crews.RecordStructureChange(ctx, bench.user, domain.StructureChangeRecord{
		StructureID: structure, Version: 1, Gesture: domain.CrewChangeInstall, State: domain.StructureChangePending,
		Setup: &domain.StructureChangeSetup{Name: "Bakery", Mode: domain.CrewObserves}, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("record a request: %v", err)
	}
	if err := bench.crews.CloseStructureChange(ctx, bench.user, domain.StructureChangeRecord{
		ID: asked, State: domain.StructureChangeRefused, Answer: &domain.StructureChangeAnswer{Reason: "Too many", AnsweredAt: bench.now},
	}, bench.now); err != nil {
		t.Fatalf("record an answer: %v", err)
	}

	withoutText := map[string]int{"structure_changes": 1}
	rewrite := func(target domain.ContentReencryptTarget, ring domain.SecretKeyRing, keyID *string) {
		t.Helper()
		for table, rows := range map[string]int{"structure_versions": 2, "crews": 1, "structure_changes": 2, "structure_change_answers": 1} {
			res, err := postgres.NewContentRepo(bench.pool).ReencryptTableBatch(ctx, table, target, ring, contentports.ContentBatchCursor{}, 10, true)
			if err != nil || res.Resealed+res.Decrypted != rows || res.Unreadable != 0 {
				t.Fatalf("rewrite %s: %+v, %v, want %d rows", table, res, err, rows)
			}
			if keyID == nil {
				rows += withoutText[table]
			}
			if got := countRowsUnderKey(t, ctx, bench.pool, table, keyID); got != rows {
				t.Errorf("%s: %d rows under the wanted key, want %d", table, got, rows)
			}
		}
		structures := postgres.NewStructureRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, ring)
		crews := postgres.NewCrewRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, ring)
		record, err := structures.GetStructure(ctx, bench.user, structure)
		if err != nil || record.Name != "Support" || record.Purpose != "Answers customers" {
			t.Errorf("structure = %+v, %v", record, err)
		}
		versions, err := structures.ListStructureVersions(ctx, bench.user, structure)
		if err != nil || len(versions) != 2 || versions[0].Name != "Support" || versions[0].Purpose != "Answers customers" || versions[0].Reason != "First draft" || versions[1].Reason != "" || !reflect.DeepEqual(versions[0].Plan, plan) {
			t.Errorf("versions = %+v, %v", versions, err)
		}
		if found, err := crews.GetCrew(ctx, bench.user, crew); err != nil || found.Name != "Shop" {
			t.Errorf("crew = %+v, %v", found, err)
		}
		if changes, err := crews.ListStructureChanges(ctx, bench.user, structure); err != nil || len(changes) != 3 || changes[0].Setup.Name != "Bakery" || changes[0].Answer.Reason != "Too many" ||
			changes[1].Reason != "Opening" || changes[2].Reason != "" {
			t.Errorf("changes = %+v, %v", changes, err)
		}
	}
	active := "v2"
	rewrite(domain.ContentReencryptTargetEncrypt, next, &active)
	rewrite(domain.ContentReencryptTargetPlain, next, nil)
}

func countRowsUnderKey(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string, keyID *string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE content_key_id IS NOT DISTINCT FROM $1::text`, keyID).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}
