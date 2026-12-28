package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testhttp"
)

func sendOf(reader domain.Actor, thread domain.ThreadSummary, deckID, humanID int64, round *int) contentapp.DeckFeedbackSend {
	return contentapp.DeckFeedbackSend{
		Actor: reader, Thread: thread, DeckID: deckID, HumanAgentID: humanID, Round: round,
		Compose: func(deck domain.Deck, _ []domain.BlockRemark, _ string) (string, domain.DocumentEvent) {
			sent, _ := domain.DeckReviewClose(deck.State, deck.Round)
			return "Sent", domain.DocumentEvent{Actor: domain.HumanEventActor(reader.UserLogin), Deck: true, Feedback: true, DocumentID: deck.ID, ThreadID: thread.ID, Title: deck.Title, Round: sent}
		},
	}
}

// #2815: one answer posts one message, and each answering path records who answered.
func TestADeckAnswerIsPostedOnceAndNamesWhoAnswered(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := func(query string, args ...any) (id int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec: %v\n%s", err, query)
		}
	}
	text := func(query string, args ...any) (out string) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(&out); err != nil {
			t.Fatalf("read: %v\n%s", err, query)
		}
		return out
	}
	ownerID := seed(`INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	otherID := seed(`INSERT INTO users (login, display_name, email) VALUES ('other', 'Other', 'other@example.test') RETURNING id`)
	orgID := seed(`INSERT INTO organizations (name) VALUES ('Org') RETURNING id`)
	teamID := seed(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Team') RETURNING id`, orgID)
	exec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2), ($1, $3)`, teamID, ownerID, otherID)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, ownerID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	newThread := func(subject string) int64 {
		t.Helper()
		return seed(`INSERT INTO threads (subject, team_id, created_by, scope) VALUES ($1, $2, $3, 'team') RETURNING id`, subject, teamID, agentID)
	}
	threadID := newThread("Decks")

	repo := postgres.NewContentRepo(pool)
	tx := postgres.NewTxManager(pool)
	svc := testhttp.NewTestContentService(tx, repo, nil, ports.RealClock{}, domain.SecretKeyRing{})
	thread := domain.ThreadSummary{ID: threadID, TeamID: &teamID}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, UserLogin: "owner"}
	ownerHuman, err := repo.EnsureHumanAgent(ctx, ownerID, "owner", time.Now().UTC())
	if err != nil {
		t.Fatalf("owner agent: %v", err)
	}
	otherHuman, err := repo.EnsureHumanAgent(ctx, otherID, "other", time.Now().UTC())
	if err != nil {
		t.Fatalf("other agent: %v", err)
	}

	question, content, blue, red := "Which?", "One", "blue", "red"
	delivered := func() (domain.Deck, domain.Block) {
		t.Helper()
		deck, err := repo.CreateDeck(ctx, domain.Deck{ThreadID: threadID, Title: "Colours", OwnerAgent: agentID, Nature: "decide", Question: &question}, false, "", time.Now().UTC())
		if err != nil {
			t.Fatalf("create deck: %v", err)
		}
		panel, err := repo.CreateBlock(ctx, domain.Block{DeckID: deck.ID, ThreadID: threadID, Type: "text", Content: &content, Choices: []domain.DeckChoice{{Key: "blue", Label: "Blue"}, {Key: "red", Label: "Red"}}, CreatedBy: agentID, OwnerAgent: agentID}, time.Now().UTC())
		if err != nil {
			t.Fatalf("add block: %v", err)
		}
		if _, _, _, err := repo.MarkDeckReady(ctx, threadID, deck.ID, agentID, nil, time.Now().UTC()); err != nil {
			t.Fatalf("deliver: %v", err)
		}
		return deck, panel
	}
	send := func(ctx context.Context, deckID int64) bool {
		t.Helper()
		_, messageID, _, err := svc.SendDeckFeedback(ctx, ownerID, sendOf(owner, thread, deckID, ownerHuman, nil))
		if err != nil {
			t.Errorf("send: %v", err)
		}
		return messageID != nil
	}
	answeredRound := func(userID, deckID int64) string {
		t.Helper()
		return text(`SELECT COALESCE((SELECT answered_round::text || CASE WHEN answered_at IS NULL THEN ' undated' ELSE '' END
			FROM deck_reads WHERE user_id = $1 AND deck_id = $2), '')`, userID, deckID)
	}
	messages := func() string {
		t.Helper()
		return text(`SELECT COUNT(*)::text FROM messages WHERE thread_id = $1 AND content = 'Sent'`, threadID)
	}
	rows := func(deckID int64) string {
		t.Helper()
		return text(`SELECT (SELECT to_jsonb(d)::text FROM decks d WHERE d.id = $1)
			|| (SELECT jsonb_agg(to_jsonb(r) ORDER BY r.user_id)::text FROM deck_reads r WHERE r.deck_id = $1)`, deckID)
	}

	deck, panel := delivered()
	late := make(chan bool, 1)
	var first bool
	if err := tx.WithinTx(ctx, func(held context.Context) error {
		first = send(held, deck.ID)
		go func() { late <- send(ctx, deck.ID) }()
		time.Sleep(200 * time.Millisecond)
		return nil
	}); err != nil {
		t.Fatalf("first send: %v", err)
	}
	if second := <-late; !first || second || messages() != "1" {
		t.Fatalf("simultaneous sends posted %v and %v, %s messages", first, second, messages())
	}
	if got, none := answeredRound(ownerID, deck.ID), answeredRound(otherID, deck.ID); got != "1" || none != "" {
		t.Fatalf("after a send: owner %q, other %q", got, none)
	}

	saved := make(chan error, 1)
	if err := tx.WithinTx(ctx, func(held context.Context) error {
		send(held, deck.ID)
		go func() {
			_, _, err := svc.SetBlockStatus(ctx, owner, threadID, panel.ID, contentapp.SetBlockStatusInput{Status: &blue, Version: panel.Version})
			saved <- err
		}()
		time.Sleep(200 * time.Millisecond)
		return nil
	}); err != nil {
		t.Fatalf("send: %v", err)
	}
	if err := <-saved; err != nil {
		t.Fatalf("choose: %v", err)
	}
	if !send(ctx, deck.ID) || send(ctx, deck.ID) {
		t.Fatalf("the choice saved meanwhile is sent once, %s messages", messages())
	}

	if _, err := svc.FileUIDocuments(ctx, contentapp.FileUIDocumentsInput{UserID: ownerID, Now: time.Now().UTC(),
		Items: []contentapp.UIFileDocumentItem{{DeckID: deck.ID, ThreadID: threadID}}}); err != nil {
		t.Fatalf("file: %v", err)
	}
	before := rows(deck.ID)
	if send(ctx, deck.ID) || rows(deck.ID) != before {
		t.Fatalf("a send with nothing new wrote:\n%s\n%s", before, rows(deck.ID))
	}

	if _, err := svc.FileUIDocuments(ctx, contentapp.FileUIDocumentsInput{UserID: otherID, Now: time.Now().UTC(),
		Items: []contentapp.UIFileDocumentItem{{DeckID: deck.ID, ThreadID: threadID}}}); err != nil {
		t.Fatalf("file without answering: %v", err)
	}
	if got := answeredRound(otherID, deck.ID); got != "" {
		t.Fatalf("filing without an answer recorded %q", got)
	}

	if _, err := svc.TakeOutUIDocuments(ctx, contentapp.TakeOutUIDocumentsInput{UserID: ownerID, Now: time.Now().UTC(),
		Items: []contentapp.UITakeOutDocumentItem{{DeckID: deck.ID, State: "filed"}}}); err != nil {
		t.Fatalf("take out: %v", err)
	}

	if _, err := repo.AdvanceDeckToNextRound(ctx, deck.ID); err != nil {
		t.Fatalf("advance: %v", err)
	}
	if _, _, _, err := repo.MarkDeckReady(ctx, threadID, deck.ID, agentID, nil, time.Now().UTC()); err != nil {
		t.Fatalf("deliver again: %v", err)
	}
	history := func(userID, deckID int64) (mine bool, decidedBy string) {
		t.Helper()
		entries, err := postgres.NewUIRepo(pool).ListForYouHistoryEntries(ctx, userID, false, 50, time.Now().UTC())
		if err != nil {
			t.Fatalf("history: %v", err)
		}
		for _, entry := range entries {
			if entry.Kind == "deck" && entry.ID == deckID {
				return entry.DecidedByMe, entry.DecidedBy
			}
		}
		t.Fatalf("deck %d is not in the history of user %d", deckID, userID)
		return false, ""
	}
	another, choice := delivered()
	if _, _, err := svc.SetBlockStatus(ctx, owner, threadID, choice.ID, contentapp.SetBlockStatusInput{Status: &red, Version: choice.Version}); err != nil {
		t.Fatalf("choose: %v", err)
	}
	send(ctx, another.ID)
	if mine, decidedBy := history(ownerID, another.ID); !mine || decidedBy != "Owner" {
		t.Fatalf("history of who answered: %v %q", mine, decidedBy)
	}
	if mine, decidedBy := history(otherID, another.ID); mine || decidedBy != "" {
		t.Fatalf("history of another reader: %v %q", mine, decidedBy)
	}
	exec(`DELETE FROM deck_reads WHERE deck_id = $1 AND user_id = $2`, deck.ID, otherID)
	if _, err := svc.FileUIDocuments(ctx, contentapp.FileUIDocumentsInput{UserID: otherID, Now: time.Now().UTC(),
		Items: []contentapp.UIFileDocumentItem{{DeckID: deck.ID, ThreadID: threadID,
			SystemMessage: &contentapp.UIDeckSystemMessage{Thread: thread, CausedByAgent: otherHuman, Content: "Filed", EventData: []byte(`{}`)}}}}); err != nil {
		t.Fatalf("file with an answer: %v", err)
	}
	if got, mine := answeredRound(otherID, deck.ID), answeredRound(ownerID, deck.ID); got != "2" || mine != "1" {
		t.Fatalf("after filing with an answer: other %q, owner %q", got, mine)
	}
	if mine, _ := history(ownerID, deck.ID); mine {
		t.Fatal("an answer to round 1 claims round 2")
	}
	if mine, decidedBy := history(otherID, deck.ID); !mine || decidedBy != "Other" {
		t.Fatalf("history of round 2: %v %q", mine, decidedBy)
	}

	closed, _ := delivered()
	shown, err := repo.GetDeck(ctx, threadID, closed.ID, false)
	if err != nil {
		t.Fatalf("read the deck: %v", err)
	}
	event := domain.DocumentEvent{Actor: domain.HumanEventActor("other"), Deck: true, DocumentID: closed.ID, ThreadID: threadID, Title: closed.Title}
	if _, _, err := svc.FinalizeDeckReviewExit(ctx, otherID, thread, shown, otherHuman, "Done", event, true, domain.DeckAccessModeEdit); err != nil {
		t.Fatalf("review exit: %v", err)
	}
	if got, none := answeredRound(otherID, closed.ID), answeredRound(ownerID, closed.ID); got != "1" || none != "" {
		t.Fatalf("after a review exit: other %q, owner %q", got, none)
	}

	shared, _ := delivered()
	readOnlyID := newThread("Read only")
	exec(`INSERT INTO deck_threads (deck_id, thread_id, is_origin, access_mode, attached_at, attached_by_agent)
		VALUES ($1, $2, FALSE, 'read', now(), $3)`, shared.ID, readOnlyID, agentID)
	if _, err := svc.AddDeckGlobalRemark(ctx, owner, shared.ID, readOnlyID, "A remark", nil, nil); err != nil {
		t.Fatalf("remark from the read-only thread: %v", err)
	}
	_, messageID, _, err := svc.SendDeckFeedback(ctx, ownerID, sendOf(owner, domain.ThreadSummary{ID: readOnlyID, TeamID: &teamID}, shared.ID, ownerHuman, nil))
	if err != nil || messageID == nil {
		t.Fatalf("read-only send: %v, %v", messageID, err)
	}
	if got := answeredRound(ownerID, shared.ID); got != "" {
		t.Fatalf("a read-only send recorded %q", got)
	}
	if !send(ctx, shared.ID) || answeredRound(ownerID, shared.ID) != "1" || send(ctx, shared.ID) {
		t.Fatalf("the original thread records the answer once: %q", answeredRound(ownerID, shared.ID))
	}
}
