package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testhttp"
)

func TestAnAnswerAndAnEditAtTheSameMomentLoseNothing(t *testing.T) {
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
	userID := seed(`INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	threadID := seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Decks', $1, $2, 'personal') RETURNING id`, userID, agentID)

	repo := postgres.NewContentRepo(pool)
	tx := postgres.NewTxManager(pool)
	now := time.Now().UTC()
	svc := testhttp.NewTestContentService(tx, repo, nil, ports.NewFakeClock(now.Add(time.Minute)), domain.SecretKeyRing{})
	reader := domain.Actor{Kind: domain.ActorOperator, UserID: userID, UserLogin: "owner"}
	author := domain.Actor{Kind: domain.ActorSession, UserID: userID, MachineID: machineID, AgentID: agentID}
	thread := domain.ThreadSummary{ID: threadID, OwnerUserID: &userID}
	blue, question := "blue", "Which?"

	for _, editFirst := range []bool{false, true} {
		deck, err := repo.CreateDeck(ctx, domain.Deck{ThreadID: threadID, Title: "Colours", OwnerAgent: agentID, Nature: "decide", Question: &question}, false, "", now)
		if err != nil {
			t.Fatalf("create deck: %v", err)
		}
		text := "One"
		panel, err := repo.CreateBlock(ctx, domain.Block{DeckID: deck.ID, ThreadID: threadID, Type: "text", Content: &text, Choices: []domain.DeckChoice{{Key: "blue", Label: "Blue"}, {Key: "red", Label: "Red"}}, CreatedBy: agentID, OwnerAgent: agentID}, now)
		if err != nil {
			t.Fatalf("add block: %v", err)
		}
		if _, err := pool.Exec(ctx, `UPDATE decks SET state = 'ready', ready_at = $2 WHERE id = $1`, deck.ID, now); err != nil {
			t.Fatalf("deliver: %v", err)
		}
		if _, err := svc.RecordUIDeckVisit(ctx, userID, deck.ID, false, nil, now.Add(time.Second)); err != nil {
			t.Fatalf("open: %v", err)
		}
		shown, err := repo.GetDeck(ctx, threadID, deck.ID, false)
		if err != nil {
			t.Fatalf("read the deck: %v", err)
		}
		round := 1
		answer := func(ctx context.Context) error {
			if _, err := svc.SetBlockStatus(ctx, reader, threadID, panel.ID, contentapp.SetBlockStatusInput{Status: &blue, Version: panel.Version, Round: &round}); err != nil {
				return err
			}
			humans, err := repo.ListOperatorHumanAgentIDs(ctx, userID)
			if err != nil {
				return err
			}
			event := domain.DocumentEvent{Actor: domain.HumanEventActor("owner"), Deck: true, Feedback: true, DocumentID: deck.ID, ThreadID: threadID, Title: deck.Title, Round: round}
			_, err = svc.SendDeckFeedback(ctx, userID, thread, threadID, shown, humans[0], "Sent", event, domain.DeckAccessModeEdit)
			return err
		}
		edit := func(ctx context.Context) error {
			changed := "One again"
			current, err := repo.GetBlock(ctx, threadID, panel.ID)
			if err != nil {
				return err
			}
			return svc.EditBlock(ctx, author, contentapp.EditBlockInput{ThreadID: threadID, BlockID: panel.ID, AgentID: agentID, Version: current.Version, Content: &changed})
		}
		first, second := answer, edit
		if editFirst {
			first, second = edit, answer
		}
		late := make(chan error, 1)
		err = tx.WithinTx(ctx, func(held context.Context) error {
			if err := first(held); err != nil {
				return err
			}
			go func() { late <- second(ctx) }()
			time.Sleep(200 * time.Millisecond)
			return nil
		})
		if err != nil {
			t.Fatalf("edit first=%v, first gesture: %v", editFirst, err)
		}
		err = <-late
		if !editFirst && errors.Is(err, domain.ErrConflict) {
			err = edit(ctx)
		}
		if err != nil {
			t.Fatalf("edit first=%v, second gesture: %v", editFirst, err)
		}

		past, _, err := repo.GetDeckForRound(ctx, threadID, deck.ID, false, 1)
		if err != nil {
			t.Fatalf("read version 1: %v", err)
		}
		if len(past.Blocks) != 1 || past.Blocks[0].Status == nil || *past.Blocks[0].Status != blue {
			t.Errorf("edit first=%v: the choice on version 1 is lost: %+v", editFirst, past.Blocks)
		}
		sends, err := repo.ListDeckSends(ctx, []int64{deck.ID})
		if err != nil || len(sends[deck.ID]) != 1 || sends[deck.ID][0].Round != 1 {
			t.Errorf("edit first=%v: sends %+v, %v", editFirst, sends[deck.ID], err)
		}
		answered, err := repo.AnsweredDecks(ctx, []int64{deck.ID})
		if err != nil || !answered[deck.ID] {
			t.Errorf("edit first=%v: version 1 is not marked answered, %v", editFirst, err)
		}
	}
}

func TestDeliveringAnOpenVersionAgainKeepsItOpen(t *testing.T) {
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
	userID := seed(`INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	threadID := seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Decks', $1, $2, 'personal') RETURNING id`, userID, agentID)

	repo := postgres.NewContentRepo(pool)
	tx := postgres.NewTxManager(pool)
	now := time.Now().UTC()
	svc := testhttp.NewTestContentService(tx, repo, nil, ports.NewFakeClock(now.Add(time.Minute)), domain.SecretKeyRing{})
	reader := domain.Actor{Kind: domain.ActorOperator, UserID: userID, UserLogin: "owner"}
	author := domain.Actor{Kind: domain.ActorSession, UserID: userID, MachineID: machineID, AgentID: agentID}
	blue, question, text, changed := "blue", "Which?", "One", "One again"

	deck, err := repo.CreateDeck(ctx, domain.Deck{ThreadID: threadID, Title: "Colours", OwnerAgent: agentID, Nature: "decide", Question: &question}, false, "", now)
	if err != nil {
		t.Fatalf("create deck: %v", err)
	}
	panel, err := repo.CreateBlock(ctx, domain.Block{DeckID: deck.ID, ThreadID: threadID, Type: "text", Content: &text, Choices: []domain.DeckChoice{{Key: "blue", Label: "Blue"}, {Key: "red", Label: "Red"}}, CreatedBy: agentID, OwnerAgent: agentID}, now)
	if err != nil {
		t.Fatalf("add block: %v", err)
	}
	if _, _, _, err := repo.MarkDeckReady(ctx, threadID, deck.ID, agentID, nil, now); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	if _, err := svc.RecordUIDeckVisit(ctx, userID, deck.ID, false, nil, now.Add(time.Second)); err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := svc.SetBlockStatus(ctx, reader, threadID, panel.ID, contentapp.SetBlockStatusInput{Status: &blue, Version: panel.Version}); err != nil {
		t.Fatalf("choose: %v", err)
	}
	if _, _, _, err := repo.MarkDeckReady(ctx, threadID, deck.ID, agentID, nil, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("deliver again: %v", err)
	}
	current, err := repo.GetBlock(ctx, threadID, panel.ID)
	if err != nil {
		t.Fatalf("read the panel: %v", err)
	}
	if err := svc.EditBlock(ctx, author, contentapp.EditBlockInput{ThreadID: threadID, BlockID: panel.ID, AgentID: agentID, Version: current.Version, Content: &changed}); err != nil {
		t.Fatalf("edit: %v", err)
	}
	past, _, err := repo.GetDeckForRound(ctx, threadID, deck.ID, false, 1)
	if err != nil || len(past.Blocks) != 1 || past.Blocks[0].Status == nil || *past.Blocks[0].Status != blue {
		t.Errorf("version 1 lost the choice: %+v, %v", past.Blocks, err)
	}
	var round int
	if err := pool.QueryRow(ctx, `SELECT round FROM decks WHERE id = $1`, deck.ID).Scan(&round); err != nil || round != 2 {
		t.Errorf("the edit went to version %d, %v", round, err)
	}
}

func TestFilingAndADeliveryAtTheSameMomentNeverFileTheNewVersion(t *testing.T) {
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
	userID := seed(`INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	threadID := seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Decks', $1, $2, 'personal') RETURNING id`, userID, agentID)

	repo := postgres.NewContentRepo(pool)
	tx := postgres.NewTxManager(pool)
	now := time.Now().UTC()
	svc := testhttp.NewTestContentService(tx, repo, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})

	for _, deliveredFirst := range []bool{false, true} {
		deck, err := repo.CreateDeck(ctx, domain.Deck{ThreadID: threadID, Title: "Colours", OwnerAgent: agentID, Nature: "read"}, false, "", now)
		if err != nil {
			t.Fatalf("create deck: %v", err)
		}
		text := "One"
		if _, err := repo.CreateBlock(ctx, domain.Block{DeckID: deck.ID, ThreadID: threadID, Type: "text", Content: &text, CreatedBy: agentID, OwnerAgent: agentID}, now); err != nil {
			t.Fatalf("add block: %v", err)
		}
		if _, err := pool.Exec(ctx, `UPDATE decks SET state = 'ready', ready_at = $2 WHERE id = $1`, deck.ID, now); err != nil {
			t.Fatalf("deliver: %v", err)
		}
		if _, err := repo.AdvanceDeckToNextRound(ctx, deck.ID); err != nil {
			t.Fatalf("advance: %v", err)
		}
		var filed contentapp.FileUIDocumentsResult
		file := func(ctx context.Context) (err error) {
			filed, err = svc.FileUIDocuments(ctx, contentapp.FileUIDocumentsInput{UserID: userID, Now: now,
				Items: []contentapp.UIFileDocumentItem{{DeckID: deck.ID, ThreadID: threadID, Version: 1}}})
			return err
		}
		deliver := func(ctx context.Context) error {
			_, _, _, err := repo.MarkDeckReady(ctx, threadID, deck.ID, agentID, nil, now)
			return err
		}
		first, second := file, deliver
		if deliveredFirst {
			first, second = deliver, file
		}
		late := make(chan error, 1)
		err = tx.WithinTx(ctx, func(held context.Context) error {
			if err := first(held); err != nil {
				return err
			}
			go func() { late <- second(ctx) }()
			time.Sleep(200 * time.Millisecond)
			return nil
		})
		if err != nil {
			t.Fatalf("delivered first=%v, first gesture: %v", deliveredFirst, err)
		}
		if err := <-late; err != nil {
			t.Fatalf("delivered first=%v, second gesture: %v", deliveredFirst, err)
		}
		if got := len(filed.Filed) == 1; got == deliveredFirst {
			t.Errorf("delivered first=%v: filing answered %+v", deliveredFirst, filed)
		}
		var state string
		if err := pool.QueryRow(ctx, `SELECT state FROM decks WHERE id = $1`, deck.ID).Scan(&state); err != nil || state != "ready" {
			t.Errorf("delivered first=%v: version 2 is %q, %v", deliveredFirst, state, err)
		}
	}
}

func TestAMoveWaitingForAFirstVisitOpensTheNextVersion(t *testing.T) {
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
	userID := seed(`INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	threadID := seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Decks', $1, $2, 'personal') RETURNING id`, userID, agentID)

	repo := postgres.NewContentRepo(pool)
	tx := postgres.NewTxManager(pool)
	now := time.Now().UTC()
	svc := testhttp.NewTestContentService(tx, repo, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})
	author := domain.Actor{Kind: domain.ActorSession, UserID: userID, MachineID: machineID, AgentID: agentID}

	deck, err := repo.CreateDeck(ctx, domain.Deck{ThreadID: threadID, Title: "Colours", OwnerAgent: agentID, Nature: "read"}, false, "", now)
	if err != nil {
		t.Fatalf("create deck: %v", err)
	}
	add := func(text string) domain.Block {
		t.Helper()
		b, err := repo.CreateBlock(ctx, domain.Block{DeckID: deck.ID, ThreadID: threadID, Type: "text", Content: &text, CreatedBy: agentID, OwnerAgent: agentID}, now)
		if err != nil {
			t.Fatalf("add block: %v", err)
		}
		return b
	}
	first, second := add("One"), add("Two")
	if _, err := pool.Exec(ctx, `UPDATE decks SET state = 'ready', ready_at = $2 WHERE id = $1`, deck.ID, now); err != nil {
		t.Fatalf("deliver: %v", err)
	}

	late := make(chan error, 1)
	err = tx.WithinTx(ctx, func(held context.Context) error {
		if _, err := svc.RecordUIDeckVisit(held, userID, deck.ID, false, nil, now.Add(time.Second)); err != nil {
			return err
		}
		go func() {
			late <- svc.MoveBlock(ctx, author, threadID, first.ID, agentID, nil, contentapp.MoveBlockInput{Version: first.Version, After: &second.ID})
		}()
		time.Sleep(200 * time.Millisecond)
		return nil
	})
	if err != nil {
		t.Fatalf("visit: %v", err)
	}
	if err := <-late; err != nil {
		t.Fatalf("move: %v", err)
	}
	var round int
	if err := pool.QueryRow(ctx, `SELECT round FROM decks WHERE id = $1`, deck.ID).Scan(&round); err != nil || round != 2 {
		t.Errorf("the move changed the version being read: round %d, %v", round, err)
	}
}
