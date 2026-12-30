package postgres_test

import (
	"context"
	"io/fs"
	"sync"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestDeckFavoritesMigration000141(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000141_")); err != nil {
		t.Fatalf("migrate pre-000141: %v", err)
	}
	var userID, machineID, agentID, threadID, deckID, first, second int64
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
	seed(&deckID, `INSERT INTO decks (thread_id, title, owner_agent, state, round) VALUES ($1, 'Deck', $2, 'ready', 1) RETURNING id`, threadID, agentID)
	insertBlock := `INSERT INTO blocks (deck_id, thread_id, position, type, content, version, created_by, owner_agent, updated_by)
		VALUES ($1, $2, $3, 'text', 'A', 1, $4, $4, $4) RETURNING id`
	seed(&first, insertBlock, deckID, threadID, 1, agentID)
	seed(&second, insertBlock, deckID, threadID, 2, agentID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000141: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000141_deck_favorites.sql")
	if err != nil {
		t.Fatalf("read 000141: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000141: %v", err)
	}

	// Two windows mark a different panel of the same section at once: the deck lock
	// puts them one after the other, and the second moves the mark.
	repo, tx := postgres.NewContentRepo(pool), postgres.NewTxManager(pool)
	var wg sync.WaitGroup
	for _, blockID := range []int64{first, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := tx.WithinTx(ctx, func(txCtx context.Context) error {
				if _, err := repo.LockDeckVersion(txCtx, deckID); err != nil {
					return err
				}
				blocks := []domain.Block{{ID: first, Type: "text"}, {ID: second, Type: "text"}}
				var marks []domain.FavoriteMark
				rows, err := postgres.QuerierFromContext(txCtx, pool).Query(txCtx, `SELECT block_id FROM deck_favorites WHERE deck_id = $1`, deckID)
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var held int64
					if err := rows.Scan(&held); err != nil {
						return err
					}
					marks = append(marks, domain.FavoriteMark{BlockID: &held, ByAgent: agentID})
				}
				if err := rows.Err(); err != nil {
					return err
				}
				next, _, refusal := domain.SetFavorite(blocks, marks, blockID, true, agentID, time.Now().UTC())
				if refusal != nil {
					return refusal
				}
				return repo.ReplaceDeckFavorites(txCtx, deckID, next)
			})
			if err != nil {
				t.Errorf("mark %d: %v", blockID, err)
			}
		}()
	}
	wg.Wait()
	var held int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM deck_favorites WHERE deck_id = $1`, deckID).Scan(&held); err != nil || held != 1 {
		t.Fatalf("favorites = %d (%v), want 1", held, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO deck_favorites (deck_id, section_id, block_id, by_agent, marked_at)
		VALUES ($1, 0, NULL, $2, now())`, deckID, agentID); err == nil {
		t.Fatal("a second row for the same section was accepted")
	}
}
