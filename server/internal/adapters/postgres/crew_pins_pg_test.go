package postgres_test

import (
	"errors"
	"strings"
	"testing"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

type pinnedBench struct {
	*structureBench
	crew, thread, source      int64
	rules, rulesFile, private int64
}

func newPinnedBench(t *testing.T) *pinnedBench {
	t.Helper()
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	pins := &pinnedBench{structureBench: bench}
	pins.source = bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Private talk', $1, 'personal', $2) RETURNING id`, bench.gemini, bench.user)
	pins.rules = pins.document("Rules")
	file := func(name string) int64 {
		return bench.id(`INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, created_by) VALUES ($1, $2, 'image/png', 1, $3, $2, $4) RETURNING id`,
			pins.source, name, strings.Repeat("a", 64), bench.gemini)
	}
	pins.rulesFile, pins.private = file("plan.png"), file("private.png")
	pgExec(t, bench.ctx, bench.pool, `INSERT INTO blocks (deck_id, thread_id, position, type, attachment_id, version, created_by, owner_agent, updated_by) VALUES ($1, $2, 1, 'attachment', $3, 1, $4, $4, $4)`,
		pins.rules, pins.source, pins.rulesFile, bench.gemini)
	pins.crew = bench.install(supportPlan(""), map[domain.PlanDocumentKey]int64{"rules": pins.rules})
	pins.thread = bench.standing(pins.crew)
	return pins
}

func (pins *pinnedBench) document(title string) int64 {
	pins.t.Helper()
	return pins.id(`INSERT INTO decks (thread_id, title, owner_agent, nature) VALUES ($1, $2, $3, 'read') RETURNING id`, pins.source, title, pins.gemini)
}

func (pins *pinnedBench) reads(moment string, actor domain.Actor, document int64, want bool) {
	pins.t.Helper()
	content := pins.content()
	deck, _, err := content.GetDeckForRound(pins.ctx, actor, pins.thread, document, false, 0)
	if (err == nil) != want || (err != nil && !errors.Is(err, domain.ErrNotFound)) {
		pins.t.Errorf("%s: read = %v, want it open %v", moment, err, want)
	}
	if err == nil && (deck.AccessMode != domain.DeckAccessModeRead || deck.StructureOrigin == nil || deck.StructureOrigin.CrewID != pins.crew || deck.PinnedAt == nil) {
		pins.t.Errorf("%s: read as %+v", moment, deck)
	}
	listed := false
	decks, err := content.ListDecks(pins.ctx, actor, pins.thread, false, 10)
	for _, shown := range decks {
		listed = listed || shown.ID == document
	}
	if listed != want || (err != nil && !errors.Is(err, domain.ErrNotFound)) {
		pins.t.Errorf("%s: listed %v, %v, want %v", moment, listed, err, want)
	}
	recalled := false
	pinned, err := postgres.NewMemoryRecallRepo(pins.pool).WithContentEncryption(domain.ContentEncryptionOn, pins.ring).PinnedDocuments(pins.ctx, actor, pins.thread)
	for _, shown := range pinned {
		recalled = recalled || shown.ID == document
	}
	if err != nil || recalled != want {
		pins.t.Errorf("%s: recalled %v, %v, want %v", moment, recalled, err, want)
	}
}

func TestACrewReadsWhatItsPlanPinsPG(t *testing.T) {
	pins := newPinnedBench(t)
	ctx, service := pins.ctx, pins.service()
	seated := pins.declare("aaaaa")
	hold := pins.hold(pins.crew, "desk", seated)
	agent := pins.agent(seated)

	pins.reads("the seated agent", agent, pins.rules, true)
	pins.reads("the owner", pins.owner(), pins.rules, true)
	deck, _, err := pins.content().GetDeckForRound(ctx, agent, pins.thread, pins.rules, false, 0)
	if err != nil || deck.Title != "Rules" || deck.ThreadID != pins.thread || deck.OriginThreadSubject != "" || len(deck.AttachedThreads) != 0 || len(deck.Blocks) != 1 {
		t.Errorf("the seated agent reads %+v, %v", deck, err)
	}
	if file, err := pins.content().ReadAttachmentMetadata(ctx, agent, pins.thread, pins.rulesFile); err != nil || file.Name != "plan.png" {
		t.Errorf("a file of the document: %+v, %v", file, err)
	}
	if _, err := pins.content().ReadAttachmentMetadata(ctx, agent, pins.thread, pins.private); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another file of its thread: %v, want not found", err)
	}
	if _, _, err := pins.content().GetDeckForRound(ctx, agent, pins.source, pins.rules, false, 0); err == nil {
		t.Error("the pin opens the thread of the document")
	}

	outsider := pins.declare("bbbbb")
	pgExec(t, ctx, pins.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, pins.thread, pins.claude, outsider)
	pins.reads("an agent without a seat", pins.agent(outsider), pins.rules, false)
	pins.reads("another account", domain.Actor{Kind: domain.ActorOperator, UserID: pins.stranger}, pins.rules, false)

	if _, err := service.SwitchMode(ctx, pins.owner(), pins.crew, domain.CrewBlocks, ""); err != nil {
		t.Fatalf("switch the mode: %v", err)
	}
	pins.reads("in the other mode", agent, pins.rules, true)
	pgExec(t, ctx, pins.pool, `DELETE FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, pins.thread, seated)
	pins.reads("once out of the thread", agent, pins.rules, false)
	if err := pins.launches().EnterSeatThreads(ctx, seated, pins.now); err != nil {
		t.Fatalf("come back: %v", err)
	}
	pins.reads("back in the thread", agent, pins.rules, true)
	if err := pins.crews.EndSeatHold(ctx, pins.user, hold, domain.SeatHoldFreedByOwner, pins.now); err != nil {
		t.Fatalf("free the seat: %v", err)
	}
	pins.reads("once out of the seat", agent, pins.rules, false)
	pins.hold(pins.crew, "desk", seated)
	pgExec(t, ctx, pins.pool, `UPDATE threads SET owner_user_id = $2 WHERE id = $1`, pins.source, pins.stranger)
	pins.reads("once the owner no longer reads it", agent, pins.rules, false)
	pins.reads("once the owner no longer reads it, the owner", pins.owner(), pins.rules, false)
	pgExec(t, ctx, pins.pool, `UPDATE threads SET owner_user_id = $2 WHERE id = $1`, pins.source, pins.user)

	night := pins.document("Night rules")
	view, err := service.NameDocuments(ctx, pins.owner(), pins.crew, map[domain.PlanDocumentKey]int64{"rules": night})
	if err != nil || len(view.Crews) != 1 || view.Crews[0].Documents["rules"] != night {
		t.Fatalf("name another document: %+v, %v", view.Crews, err)
	}
	pins.reads("the document named instead", agent, night, true)
	pins.reads("the document replaced", agent, pins.rules, false)
	if _, err := service.NameDocuments(ctx, pins.owner(), pins.crew, map[domain.PlanDocumentKey]int64{}); err != nil {
		t.Fatalf("go back to the default document: %v", err)
	}
	pins.reads("the default document again", agent, pins.rules, true)
	pins.remove(pins.crew)
	pins.reads("once the crew is removed", agent, pins.rules, false)
	pins.reads("once the crew is removed, the owner", pins.owner(), pins.rules, false)
}

func TestTheOriginIsShownToTheOwnerAndTheCrewPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(supportPlan(""), nil)
	thread := bench.standing(crew)
	wakeup := bench.id(`INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at) VALUES ($1, 1, 'Look', $2, $2, $2) RETURNING id`, thread, bench.now)
	pgExec(t, ctx, bench.pool, `INSERT INTO crew_wakeups (wakeup_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint)
		SELECT $1, crew_id, structure_id, version_number, 'thread', plan_key, 'wakeups' FROM crew_threads WHERE thread_id = $2`, wakeup, thread)
	seated, outsider := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, "desk", seated)
	ordinary := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, bench.claude, bench.user)

	for name, tc := range map[string]struct {
		actor   domain.Actor
		thread  int64
		isShown bool
	}{
		"the owner":               {bench.owner(), thread, true},
		"an agent of the crew":    {bench.agent(seated), thread, true},
		"an agent without a seat": {bench.agent(outsider), thread, false},
		"another account":         {domain.Actor{Kind: domain.ActorOperator, UserID: bench.stranger}, thread, false},
		"an ordinary thread":      {bench.owner(), ordinary, false},
	} {
		shown, err := bench.messaging().ListStructureOrigins(ctx, tc.actor, tc.thread)
		if err != nil || (shown.Thread != nil) != tc.isShown || (shown.Wakeups[1] != nil) != tc.isShown {
			t.Errorf("%s: %+v, %v, want it shown %v", name, shown, err, tc.isShown)
			continue
		}
		if tc.isShown && (shown.Thread.CrewID != crew || shown.Thread.Version != 1 || shown.Thread.Key != "daily" || shown.Wakeups[1].Constraint != "wakeups") {
			t.Errorf("%s: thread %+v, wake-up %+v", name, shown.Thread, shown.Wakeups[1])
		}
	}
}
