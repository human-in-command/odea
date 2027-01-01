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
		OwnerUserID: bench.user, Name: "Support", Purpose: "Answers customers", CreatedAt: bench.now,
		Layout: domain.StructureLayout{Seats: map[domain.SeatKey]domain.SheetPosition{"desk": {X: 10, Y: 20.5}}},
	}, domain.StructureVersion{Plan: plan, Documents: documents, Reason: "First draft", CreatedAt: bench.now})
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
	if err := postgres.NewTxManager(bench.pool).WithinTx(bench.ctx, func(txCtx context.Context) error {
		done, _, err := handoffs.CompleteHandoffAttachment(txCtx, request.ID, pred, bench.claude, succ, "relay", nil, bench.now)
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
	rules := bench.id(`INSERT INTO documents (thread_id, title, content, created_by) VALUES ($1, 'Rules', 'Be kind', $2) RETURNING id`, thread, bench.claude)
	plan := supportPlan("Greet everyone")
	structure := bench.create(plan, map[domain.PlanDocumentKey]int64{"rules": rules})

	var name, purpose, storedPlan, reason string
	if err := bench.pool.QueryRow(ctx, `SELECT st.name, st.purpose, v.plan, v.reason FROM structures st JOIN structure_versions v ON v.structure_id = st.id`).Scan(&name, &purpose, &storedPlan, &reason); err != nil {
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
		StructureID: structure, Plan: supportPlan("Greet and sort"), AuthorSessionID: &author, CreatedAt: bench.now,
	})
	if err != nil || second != 2 {
		t.Fatalf("second version = %d, %v", second, err)
	}
	if err := bench.structures.ValidateStructureVersion(ctx, bench.user, structure, 2, bench.now); err != nil {
		t.Fatalf("validate version 2: %v", err)
	}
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
	if err := bench.structures.SaveStructureLayout(ctx, bench.user, structure, moved); err != nil {
		t.Fatalf("move the blocks: %v", err)
	}
	record, err := bench.structures.GetStructure(ctx, bench.user, structure)
	if err != nil {
		t.Fatalf("read the structure: %v", err)
	}
	if record.Name != "Support" || record.Purpose != "Answers customers" || record.LastVersion != 2 || record.LastValidated != 2 || !reflect.DeepEqual(record.Layout, moved) {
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

	pgExec(t, ctx, bench.pool, `DELETE FROM documents WHERE id = $1`, rules)
	erased, err := bench.structures.GetStructureVersion(ctx, bench.user, structure, 1)
	if err != nil || len(erased.Documents) != 0 || !reflect.DeepEqual(erased.Plan, plan) {
		t.Errorf("version 1 after its document is erased = %+v, %v", erased, err)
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
	hold, err := bench.crews.HoldSeat(ctx, bench.user, crew, "desk", session, bench.now)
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
			_, err := bench.crews.HoldSeat(ctx, stranger, crew, "desk", session, bench.now)
			return err
		},
		"list the holds": func() error { _, err := bench.crews.ListSeatHolds(ctx, stranger, crew); return err },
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

	theirs := bench.id(`INSERT INTO repositories (owner_user_id, canonical_key, display_name) VALUES ($1, 'example/shop', 'shop') RETURNING id`, stranger)
	if _, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, RepositoryID: &theirs, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a crew on the repository of another user: %v, want not found", err)
	}
}

func TestSeatHoldsFollowTheLineagePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	structure := bench.create(supportPlan(""), nil)
	repository := bench.id(`INSERT INTO repositories (owner_user_id, canonical_key, display_name) VALUES ($1, 'example/shop', 'shop') RETURNING id`, bench.user)
	var crews []int64
	for _, name := range []string{"Shop", "Shop at night"} {
		crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, RepositoryID: &repository, Name: name, Mode: domain.CrewObserves, CreatedAt: bench.now})
		if err != nil {
			t.Fatalf("create the crew %q: %v", name, err)
		}
		crews = append(crews, crew)
	}
	crew, err := bench.crews.GetCrew(ctx, bench.user, crews[1])
	if err != nil || crew.Name != "Shop at night" || crew.Mode != domain.CrewObserves || crew.Version != 1 || crew.RepositoryID == nil || *crew.RepositoryID != repository {
		t.Fatalf("crew = %+v, %v", crew, err)
	}

	first, colleague := bench.declare("aaaaa"), bench.declare("bbbbb")
	hold := func(crew, session int64) (int64, error) {
		return bench.crews.HoldSeat(ctx, bench.user, crew, "desk", session, bench.now)
	}
	kept, err := hold(crews[0], first)
	if err != nil {
		t.Fatalf("first hold: %v", err)
	}
	if _, err := hold(crews[0], colleague); err != nil {
		t.Fatalf("a second session in the same seat: %v", err)
	}
	if _, err := hold(crews[1], first); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("a second seat for one session: %v, want a conflict", err)
	}

	successor := bench.declare("ccccc")
	bench.handOver(first, successor)
	if _, err := hold(crews[1], successor); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("a second seat for the successor: %v, want a conflict", err)
	}
	if _, err := hold(crews[1], first); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a seat for a former relay: %v, want not found", err)
	}
	holds, err := bench.crews.ListSeatHolds(ctx, bench.user, crews[0])
	if err != nil || len(holds) != 2 || holds[0].ID != kept || holds[0].SessionID != successor || holds[0].EndedAt != nil || holds[1].SessionID != colleague {
		t.Fatalf("holds after the handoff = %+v, %v", holds, err)
	}

	later := bench.now.Add(time.Hour)
	if err := bench.crews.EndSeatHold(ctx, bench.user, kept, domain.SeatHoldFreedByOwner, later); err != nil {
		t.Fatalf("free the place: %v", err)
	}
	if err := bench.crews.EndSeatHold(ctx, bench.user, kept, domain.SeatHoldSessionEnded, later); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("end a hold twice: %v, want not found", err)
	}
	if _, err := hold(crews[1], successor); err != nil {
		t.Errorf("a new seat after the former one is freed: %v", err)
	}
	holds, err = bench.crews.ListSeatHolds(ctx, bench.user, crews[0])
	if err != nil || len(holds) != 2 || holds[0].End != domain.SeatHoldFreedByOwner || holds[0].EndedAt == nil ||
		!holds[0].EndedAt.Equal(later) || !holds[0].StartedAt.Equal(bench.now) || holds[1].End != "" {
		t.Errorf("history of the holds = %+v, %v", holds, err)
	}

	bench.end(colleague, "session_left")
	if _, err := hold(crews[1], colleague); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a seat for an ended session: %v, want not found", err)
	}
}

func TestStructureTextsChangeKeyPG(t *testing.T) {
	former := pgRing(t, "v1", "a1", "")
	next := pgRing(t, "v2", "b2", "v1:"+strings.Repeat("a1", 32))
	ctx, bench := newStructureBench(t, former)
	plan := supportPlan("Greet everyone")
	structure := bench.create(plan, nil)
	if _, err := bench.structures.AddStructureVersion(ctx, bench.user, domain.StructureVersion{StructureID: structure, Plan: plan, CreatedAt: bench.now}); err != nil {
		t.Fatalf("add a version without a reason: %v", err)
	}
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewBlocks, CreatedAt: bench.now})
	if err != nil {
		t.Fatalf("create a crew: %v", err)
	}

	rewrite := func(target domain.ContentReencryptTarget, ring domain.SecretKeyRing, keyID *string) {
		t.Helper()
		for table, rows := range map[string]int{"structures": 1, "structure_versions": 2, "crews": 1} {
			res, err := postgres.NewContentRepo(bench.pool).ReencryptTableBatch(ctx, table, target, ring, contentports.ContentBatchCursor{}, 10, true)
			if err != nil || res.Resealed+res.Decrypted != rows || res.Unreadable != 0 {
				t.Fatalf("rewrite %s: %+v, %v, want %d rows", table, res, err, rows)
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
		if err != nil || len(versions) != 2 || versions[0].Reason != "First draft" || versions[1].Reason != "" || !reflect.DeepEqual(versions[0].Plan, plan) {
			t.Errorf("versions = %+v, %v", versions, err)
		}
		if found, err := crews.GetCrew(ctx, bench.user, crew); err != nil || found.Name != "Shop" {
			t.Errorf("crew = %+v, %v", found, err)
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
