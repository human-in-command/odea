package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
	"odea/server/internal/testhttp"
)

func TestChoiceOnThePreviousVersion(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var userID, machineID, agentID, threadID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	seed(&threadID, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Decks', $1, $2, 'personal') RETURNING id`, userID, agentID)

	repo := postgres.NewContentRepo(pool)
	now := time.Now().UTC()
	svc := testhttp.NewTestContentService(postgres.NewTxManager(pool), repo, nil, ports.NewFakeClock(now.Add(time.Minute)), domain.SecretKeyRing{})
	reader := domain.Actor{Kind: domain.ActorOperator, UserID: userID, UserLogin: "owner"}
	choices := []domain.DeckChoice{{Key: "blue", Label: "Blue"}, {Key: "red", Label: "Red"}}
	blue, question := "blue", "Which?"

	for _, contentChanges := range []bool{false, true} {
		deck, err := repo.CreateDeck(ctx, domain.Deck{ThreadID: threadID, Title: "Colours", OwnerAgent: agentID, Nature: "decide", Question: &question}, false, "", now)
		if err != nil {
			t.Fatalf("create deck: %v", err)
		}
		add := func(text string, panel *int64) domain.Block {
			t.Helper()
			b, err := repo.CreateBlock(ctx, domain.Block{DeckID: deck.ID, ThreadID: threadID, Type: "text", Content: &text, PanelID: panel, Choices: choices, CreatedBy: agentID, OwnerAgent: agentID}, now)
			if err != nil {
				t.Fatalf("add block: %v", err)
			}
			return b
		}
		panel := add("One", nil)
		content := add("Inside", &panel.ID)
		if _, err := repo.AdvanceDeckToNextRound(ctx, deck.ID); err != nil {
			t.Fatalf("advance: %v", err)
		}
		if contentChanges {
			text := "Inside again"
			update := contentports.BlockEditUpdate{BlockID: content.ID, Content: &text, Version: content.Version + 1, AgentID: agentID, At: now}
			if err := repo.UpdateBlockEdit(ctx, update); err != nil {
				t.Fatalf("edit: %v", err)
			}
			if err := repo.InsertBlockEditVersion(ctx, update, 2, 2, false); err != nil {
				t.Fatalf("edit version: %v", err)
			}
		} else if _, err := pool.Exec(ctx, `UPDATE decks SET state = 'ready', ready_at = $2 WHERE id = $1`, deck.ID, now); err != nil {
			t.Fatalf("deliver: %v", err)
		}

		round := 1
		if _, _, err := svc.SetBlockStatus(ctx, reader, threadID, panel.ID, contentapp.SetBlockStatusInput{Status: &blue, Version: panel.Version, Round: &round}); err != nil {
			t.Fatalf("choose on version 1: %v", err)
		}
		v, err := repo.LockDeckVersion(ctx, deck.ID)
		if err != nil {
			t.Fatalf("read the version: %v", err)
		}
		if v.Seen.Opened() {
			t.Errorf("a choice on version 1 opened version 2: %+v", v.Seen)
		}
		if contentChanges {
			text := "One again"
			update := contentports.BlockEditUpdate{BlockID: panel.ID, Content: &text, Version: 9, AgentID: agentID, At: now}
			if err := repo.UpdateBlockEdit(ctx, update); err != nil {
				t.Fatalf("edit after the choice: %v", err)
			}
			if err := repo.InsertBlockEditVersion(ctx, update, 2, 1, false); err != nil {
				t.Fatalf("edit version after the choice: %v", err)
			}
		}
		past, _, err := repo.GetDeckForRound(ctx, threadID, deck.ID, false, 1)
		if err != nil {
			t.Fatalf("read version 1: %v", err)
		}
		humans, err := repo.ListOperatorHumanAgentIDs(ctx, userID)
		if err != nil {
			t.Fatalf("read the reader: %v", err)
		}
		for _, b := range past.Blocks {
			if b.ID == panel.ID && (b.Status == nil || !slices.Contains(humans, b.UpdatedBy)) {
				t.Errorf("the choice of version 1 lost its author: %v by %d, reader %v", b.Status, b.UpdatedBy, humans)
			}
		}
		grouped, err := repo.ListVersionsRead(ctx, map[int64]int{deck.ID: 1})
		if err != nil {
			t.Fatalf("read the versions together: %v", err)
		}
		if got := grouped[deck.ID]; got.Title != past.Title || len(got.Blocks) != len(past.Blocks) ||
			domain.OpenChoices(got.Blocks) != domain.OpenChoices(past.Blocks) {
			t.Errorf("the grouped read %q %d blocks differs from version 1 %q %d blocks", got.Title, len(got.Blocks), past.Title, len(past.Blocks))
		}
		withdrawn := domain.DeckRoundAnswer{DeckID: deck.ID, Round: 1, BlockID: panel.ID, ByAgent: humans[0], At: now.Add(time.Hour)}
		if err := repo.SaveRoundAnswer(ctx, withdrawn); err != nil {
			t.Fatalf("withdraw the choice of version 1: %v", err)
		}
		if past, _, err = repo.GetDeckForRound(ctx, threadID, deck.ID, false, 1); err != nil {
			t.Fatalf("read version 1 again: %v", err)
		}
		if grouped, err = repo.ListVersionsRead(ctx, map[int64]int{deck.ID: 1}); err != nil {
			t.Fatalf("read the versions together again: %v", err)
		}
		if got := domain.OpenChoices(grouped[deck.ID].Blocks); got != domain.OpenChoices(past.Blocks) {
			t.Errorf("a withdrawn choice: %d open in the grouped read, %d on version 1", got, domain.OpenChoices(past.Blocks))
		}
		mine := "Mine"
		if _, err := repo.CreateBlock(ctx, domain.Block{DeckID: deck.ID, ThreadID: threadID, Type: "text", Content: &mine, Round: 2, Choices: choices, CreatedBy: humans[0], OwnerAgent: agentID}, now); err != nil {
			t.Fatalf("the reader adds a panel: %v", err)
		}
		if _, err := pool.Exec(ctx, `UPDATE blocks SET archived_at = $2, archived_by = $3 WHERE id = $1`, content.ID, now, humans[0]); err != nil {
			t.Fatalf("the reader archives a panel: %v", err)
		}
		if past, _, err = repo.GetDeckForRound(ctx, threadID, deck.ID, false, 1); err != nil {
			t.Fatalf("read version 1 after the reader's gestures: %v", err)
		}
		if grouped, err = repo.ListVersionsRead(ctx, map[int64]int{deck.ID: 1}); err != nil {
			t.Fatalf("read the versions together after the reader's gestures: %v", err)
		}
		ids := func(blocks []domain.Block) (out []int64) {
			for _, b := range blocks {
				out = append(out, b.ID)
			}
			slices.Sort(out)
			return out
		}
		if got, want := ids(grouped[deck.ID].Blocks), ids(past.Blocks); !slices.Equal(got, want) {
			t.Errorf("after the reader's gestures the grouped read has %v, version 1 has %v", got, want)
		}
		current, err := repo.GetBlock(ctx, threadID, panel.ID)
		if err != nil {
			t.Fatalf("read the panel: %v", err)
		}
		if answered := current.Status != nil; answered == contentChanges {
			t.Errorf("content changed=%v, current panel answered=%v", contentChanges, answered)
		}
	}
}
