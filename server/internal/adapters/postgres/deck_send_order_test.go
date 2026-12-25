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

func TestAnAnswerAndAnEditAtTheSameMomentLoseNothing(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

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
		panel, err := repo.CreateBlock(ctx, domain.Block{DeckID: deck.ID, ThreadID: threadID, Type: "text", Content: &text, Choices: []domain.DeckChoice{{Key: "blue", Label: "Blue"}}, CreatedBy: agentID, OwnerAgent: agentID}, now)
		if err != nil {
			t.Fatalf("add block: %v", err)
		}
		if _, err := pool.Exec(ctx, `UPDATE decks SET state = 'ready', ready_at = $2 WHERE id = $1`, deck.ID, now); err != nil {
			t.Fatalf("deliver: %v", err)
		}
		if _, err := svc.RecordUIDeckVisit(ctx, userID, deck.ID, false, nil, now); err != nil {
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
			return svc.EditBlock(ctx, author, contentapp.EditBlockInput{ThreadID: threadID, BlockID: panel.ID, AgentID: agentID, Version: panel.Version, Content: &changed})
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
		if err := <-late; err != nil {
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
