package postgres_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

type attachedPair struct {
	document     domain.Document
	file, remark int64
}

func (links *linkBench) attachPair(title string) attachedPair {
	links.t.Helper()
	deposited := domain.Document{ThreadID: links.thread, Title: title, Content: "The " + title, CreatedBy: links.gemini, Audience: "agents"}
	repo := postgres.NewContentRepo(links.pool).WithContentEncryption(domain.ContentEncryptionOn, links.ring)
	document, err := repo.CreateDocument(links.ctx, deposited, true, "web-gemini@laptop", time.Now())
	if err != nil || document.DeckID == nil {
		links.t.Fatalf("attach %s: %+v, %v", title, document, err)
	}
	remark := links.id(`INSERT INTO block_remarks (deck_id, thread_id, body, by_agent) VALUES ($1, $2, 'To check', $3) RETURNING id`, *document.DeckID, links.thread, links.gemini)
	return attachedPair{document: document, remark: remark, file: links.id(`INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, created_by, created_at) VALUES ($1, $2, 'image/png', 1, $3, $2, $4, $5) RETURNING id`,
		links.thread, title+".png", strings.Repeat("a", 64), links.gemini, time.Now())}
}

func (links *linkBench) opens(moment string, session int64, pair attachedPair, want bool) {
	links.t.Helper()
	links.opensAs(moment, links.agent(session), pair, want)
}

func (links *linkBench) opensAs(moment string, actor domain.Actor, pair attachedPair, want bool) {
	links.t.Helper()
	ctx, content, session := links.ctx, links.content(), actor.SessionID
	decks, deckErr := content.ListDecks(ctx, actor, links.thread, false, 20)
	docs, docErr := content.ListDocuments(ctx, actor, links.thread, false, 20)
	files, fileErr := content.ListAttachments(ctx, actor, links.thread, false, 20)
	matches, searchErr := postgres.NewMemorySearchRepo(links.pool, links.ring).FindMatches(ctx,
		memoryports.SearchScope{ThreadIDs: []int64{links.thread}, AgentID: actor.AgentID, SessionID: session},
		mustQuery(links.t, domain.MemorySearchInput{Text: pair.document.Title}))
	recalled, recallErr := postgres.NewMemoryRecallRepo(links.pool).WithContentEncryption(domain.ContentEncryptionOn, links.ring).PinnedDocuments(ctx, actor, links.thread)
	if err := errors.Join(deckErr, docErr, fileErr, searchErr, recallErr); err != nil {
		links.t.Fatalf("%s: %v", moment, err)
	}
	deckID := *pair.document.DeckID
	for where, isOpen := range map[string]bool{
		"the list of documents":     slices.ContainsFunc(decks, func(deck domain.Deck) bool { return deck.ID == deckID }),
		"the old list of documents": slices.ContainsFunc(docs, func(doc domain.Document) bool { return doc.ID == pair.document.ID }),
		"the list of files":         slices.ContainsFunc(files, func(file domain.Attachment) bool { return file.ID == pair.file }),
		"the search":                slices.ContainsFunc(matches, func(match domain.MemoryMatch) bool { return match.Kind != domain.MemoryResultKindMessage }),
		"the pinned documents":      slices.ContainsFunc(recalled, func(pin domain.MemoryPinnedDocument) bool { return pin.ID == deckID }),
	} {
		if isOpen != want {
			links.t.Errorf("%s: session %d sees %q in %s: %v, want %v", moment, session, pair.document.Title, where, isOpen, want)
		}
	}
	for kind, itemID := range map[domain.ThreadItemKind]int64{
		domain.ThreadItemDeck: deckID, domain.ThreadItemDocument: pair.document.ID, domain.ThreadItemFile: pair.file, domain.ThreadItemRemark: pair.remark,
	} {
		err := content.CheckThreadItem(ctx, actor, domain.ThreadItemRef{ThreadID: links.thread, Kind: kind, ID: itemID}, true)
		if (err == nil) != want || (err != nil && !errors.Is(err, domain.ErrNotFound)) {
			links.t.Errorf("%s: session %d opens the %s of %q by its number: %v, want it open %v", moment, session, kind, pair.document.Title, err, want)
		}
	}
}

func TestWhatWasAttachedBeforeTheEntryStaysHiddenPG(t *testing.T) {
	_, links := newLinkBench(t, ownerThere, deskThere)
	before := links.attachPair("Tariff")
	already := links.declare("aaaaa")
	pgExec(t, links.ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, reads_from) VALUES ($1, $2, $3, 'member', $4, $5)`,
		links.thread, links.claude, already, time.Now().Add(-time.Minute), links.past+1)
	desk, night := links.declare("bbbbb"), links.declare("ccccc")
	links.hold(links.crew, "desk", desk)
	links.hold(links.crew, "night", night)
	links.link()
	links.addNightDesk()
	after := links.attachPair("Planning")

	for session, seesBefore := range map[int64]bool{desk: true, night: false, already: true} {
		links.opens("attached before the entry", session, before, seesBefore)
		links.opens("attached after the entry", session, after, true)
	}
	heir := links.declare("ddddd")
	links.handOver(night, heir)
	links.opens("after a handoff", heir, before, false)
	links.opens("after a handoff", heir, after, true)
	elsewhere := links.id(`INSERT INTO threads (subject, created_by, scope, access, owner_user_id) VALUES ('Elsewhere', $1, 'personal', 'free', $2) RETURNING id`, links.claude, links.user)
	pgExec(t, links.ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, elsewhere, links.claude, heir)
	for pair, isSent := range map[*attachedPair]bool{&before: false, &after: true} {
		if _, _, err := links.content().ShareAttachment(links.ctx, links.agent(heir), elsewhere, links.thread, pair.file); (err == nil) != isSent {
			t.Errorf("send the file of %q to another thread: %v, want it sent %v", pair.document.Title, err, isSent)
		}
	}
	if _, err := links.content().AttachDeck(links.ctx, links.agent(heir), elsewhere, *before.document.DeckID, contentapp.AttachDeckOptions{}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("attach a hidden document to another thread: %v", err)
	}
}

func TestWhatThePlanPinsIsReadByASeatInTheThreadPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	rules := links.attachPair("Tariff")
	night := links.declare("aaaaa")
	links.hold(links.crew, "night", night)
	links.link()
	links.addNightDesk()
	pin := domain.CrewPin{Key: "rules", DocumentID: *rules.document.DeckID, StructureID: links.structure, Version: 2}
	if err := links.crews.PinThreadDocuments(ctx, links.thread, []domain.CrewPin{pin}, links.now); err != nil {
		t.Fatalf("pin: %v", err)
	}
	ref := domain.ThreadItemRef{ThreadID: links.thread, Kind: domain.ThreadItemDeck, ID: *rules.document.DeckID}
	if err := links.content().CheckThreadItem(ctx, links.agent(night), ref, true); err != nil {
		t.Errorf("a pinned document is not read: %v", err)
	}
	if err := links.content().CheckThreadItem(ctx, links.agent(night), ref, false); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a pinned document is changed: %v", err)
	}
}

func (links *linkBench) reliefOf(pred int64) int64 {
	links.t.Helper()
	due := links.now.Add(time.Hour)
	relief, err := links.launches().CreateHandoff(links.ctx, domain.Handoff{
		SessionID: pred, AgentID: links.claude, State: domain.HandoffStateLaunch, RequesterKind: domain.RequesterKindOperator, RequesterHandle: "Odea",
		OwnerUserID: &links.user, HandoffNote: "carry on", Parameters: []byte(`{"credit_switch":true}`), RequestedAt: links.now, DueAt: &due, TriggerKind: "auto",
	})
	if err != nil {
		links.t.Fatalf("request the relief of %d: %v", pred, err)
	}
	return relief.ID
}

func TestAReliefRefusedForCreditDoesNotOpenThePastPG(t *testing.T) {
	for name, tc := range map[string]struct {
		seat domain.SeatKey
		want bool
	}{"without an approved seat": {"night", false}, "with an approved seat": {"desk", true}} {
		ctx, links := newLinkBench(t, ownerThere, deskThere)
		first, refused, next := links.declare("aaaaa"), links.declare("bbbbb"), links.declare("ccccc")
		links.hold(links.crew, tc.seat, first)
		links.link()
		if tc.seat == "night" {
			links.addNightDesk()
		}
		links.reads(name, first, links.past, tc.want)
		links.attach(links.reliefOf(first), first, refused)
		pending := links.reliefOf(refused)
		pgExec(t, ctx, links.pool, `DELETE FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, links.thread, refused)
		links.attach(pending, refused, next)
		links.present(links.thread, next)
		links.reads(name+", after two reliefs", next, links.past, tc.want)
		links.reads(name+", after two reliefs", next, links.say(links.thread, "Since then"), true)
	}
}

func TestAGuestWhoCameInBeforeTheLinkComesBackPG(t *testing.T) {
	ctx, links := newLinkBench(t, deskThere)
	content := links.content()
	codes := map[string]contentapp.CreateGatewayResult{}
	for _, name := range []string{"Visitor", "Later"} {
		made, err := content.CreateGateway(ctx, links.owner(), links.thread, contentapp.CreateGatewayInput{Name: name})
		if err != nil {
			t.Fatalf("invite %s: %v", name, err)
		}
		codes[name] = made
	}
	if _, err := content.ActivateGateway(ctx, codes["Visitor"].Code); err != nil {
		t.Fatalf("let the guest in: %v", err)
	}
	links.link()
	rearmed, err := content.RearmGateway(ctx, links.owner(), links.thread, codes["Visitor"].Gateway.ID, 24, nil)
	if err != nil {
		t.Fatalf("rearm a guest who came in: %v", err)
	}
	if _, err := content.ActivateGateway(ctx, rearmed.Code); err != nil {
		t.Errorf("the new code of a guest who came in: %v", err)
	}
	if _, err := content.RearmGateway(ctx, links.owner(), links.thread, codes["Later"].Gateway.ID, 24, nil); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("rearm an access never used: %v", err)
	}
	if _, err := content.ActivateGateway(ctx, codes["Later"].Code); err == nil {
		t.Error("an access never used opens the thread")
	}
}

func TestALinkWaitsForWhoIsEnteringPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	approval, done := approvalOf(links.card()), make(chan error, 1)
	if err := postgres.NewTxManager(links.pool).WithinTx(ctx, func(txCtx context.Context) error {
		session := links.declare("aaaaa")
		if _, _, err := links.messages().AddParticipant(txCtx, domain.ThreadParticipant{ThreadID: links.thread, AgentID: links.claude, SessionID: &session, Role: "member", JoinedAt: time.Now()}); err != nil {
			return err
		}
		go func() {
			_, err := links.service().LinkThread(ctx, links.owner(), links.crew, "daily", approval)
			done <- err
		}()
		return links.waitForALock()
	}); err != nil {
		t.Fatalf("enter during the link: %v", err)
	}
	if err := <-done; !errors.Is(err, domain.ErrConflict) {
		t.Errorf("the link ignores who came in meanwhile: %v", err)
	}
}

func TestASessionOutOfALinkedThreadReadsNothingOfItPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	box := links.strangerBox()
	visitor := func(session int64) domain.Actor {
		return domain.Actor{Kind: domain.ActorSession, UserID: box.user, AgentID: box.agent, AgentName: "codex-bob", MachineName: "box-bob", MachineID: box.machine, SessionID: session}
	}
	ownIn, ownOut := links.agent(links.declare("aaaaa")), links.agent(links.declare("bbbbb"))
	theirsIn, theirsOut := visitor(links.declareOn(box, "ccccc")), visitor(links.declareOn(box, "ddddd"))
	for _, actor := range []domain.Actor{ownIn, theirsIn} {
		pgExec(t, ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
			links.thread, actor.AgentID, actor.SessionID, time.Now().Add(-time.Minute))
	}
	before := links.attachPair("Tariff")
	links.opensAs("in an ordinary thread", ownOut, before, true)
	links.link()
	after := links.attachPair("Planning")
	for name, tc := range map[string]struct {
		in, out domain.Actor
	}{"an agent of the owner": {ownIn, ownOut}, "an agent of another account": {theirsIn, theirsOut}} {
		elsewhere := links.id(`INSERT INTO threads (subject, created_by, scope, access, owner_user_id) VALUES ('Elsewhere', $1, 'personal', 'free', $2) RETURNING id`, tc.out.AgentID, tc.out.UserID)
		pgExec(t, ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, elsewhere, tc.out.AgentID, tc.out.SessionID)
		for _, pair := range []attachedPair{before, after} {
			links.opensAs(name+", in the thread", tc.in, pair, true)
			links.opensAs(name+", out of the thread", tc.out, pair, false)
			deckID := *pair.document.DeckID
			if err := links.content().CheckThreadItem(ctx, tc.out, domain.ThreadItemRef{ThreadID: links.thread, Kind: domain.ThreadItemDeck, ID: deckID}, false); !errors.Is(err, domain.ErrNotFound) {
				t.Errorf("%s, out of the thread, changes %q: %v", name, pair.document.Title, err)
			}
			if _, _, err := links.content().ShareAttachment(ctx, tc.out, elsewhere, links.thread, pair.file); err == nil {
				t.Errorf("%s, out of the thread, sends the file of %q elsewhere", name, pair.document.Title)
			}
			if _, err := links.content().AttachDeck(ctx, tc.out, elsewhere, deckID, contentapp.AttachDeckOptions{}); !errors.Is(err, domain.ErrNotFound) {
				t.Errorf("%s, out of the thread, attaches %q elsewhere: %v", name, pair.document.Title, err)
			}
		}
	}
	whole := links.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'helper', 'codex', 'example/repo') RETURNING id`, links.machine)
	pgExec(t, ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, role, joined_at) VALUES ($1, $2, 'member', $3)`, links.thread, whole, time.Now().Add(-time.Hour))
	session := links.declareOn(accountBox{user: links.user, machine: links.machine, agent: whole}, "eeeee")
	links.opensAs("invited as a whole agent", domain.Actor{Kind: domain.ActorSession, UserID: links.user, AgentID: whole, AgentName: "helper", MachineName: "laptop", MachineID: links.machine, SessionID: session}, before, true)
}
