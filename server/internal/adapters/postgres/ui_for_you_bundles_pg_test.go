package postgres_test

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/server/internal/reqcache"
	"odea/server/internal/testpg"
)

type deckFacts struct {
	self     map[int64]struct{}
	toReview []contentports.DeckToReviewBlockRow
	news     []contentports.DeckNewsRef
	threads  map[int64][]domain.DeckThreadLink
	turns    map[int64]domain.Deck
	previews []contentports.DeckPreviewBlockRow
}

func readDeckFacts(ctx context.Context, t *testing.T, repo *postgres.ContentRepo, userID int64, deckIDs []int64) deckFacts {
	t.Helper()
	var out deckFacts
	var errs [6]error
	out.self, errs[0] = repo.ListHumanSelfAgentIDs(ctx, userID)
	out.toReview, errs[1] = repo.ListDeckToReviewBlocks(ctx, deckIDs)
	out.news, errs[2] = repo.ListDeckNewsRefs(ctx, userID, deckIDs)
	out.threads, errs[3] = repo.ListVisibleDeckThreadsBulk(ctx, userID, deckIDs)
	out.turns, errs[4] = repo.ListDeckTurnFacts(ctx, deckIDs)
	out.previews, errs[5] = repo.ListDeckPreviewBlocks(ctx, deckIDs)
	for i, err := range errs {
		if err != nil {
			t.Fatalf("deck fact %d: %v", i, err)
		}
	}
	slices.SortFunc(out.toReview, func(a, b contentports.DeckToReviewBlockRow) int {
		return cmp.Or(cmp.Compare(a.DeckID, b.DeckID), cmp.Compare(a.BlockType, b.BlockType))
	})
	slices.SortFunc(out.news, func(a, b contentports.DeckNewsRef) int {
		return cmp.Or(cmp.Compare(a.DeckID, b.DeckID), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.BlockID, b.BlockID))
	})
	return out
}

func TestForYouGroupedReadsAreOneStatementEach(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}

	owner := one(`INSERT INTO users (login, display_name, email, state) VALUES ('grp-owner', 'Alice', 'grp-owner@example.test', 'active') RETURNING id`)
	machine := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('grp-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, owner, now)
	human := one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'grp-owner', 'human', '', $3, $3) RETURNING id`, machine, owner, now)
	agent := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'grp-agent', 'claude-code', 'alpha', $2, $2) RETURNING id`, machine, now)
	parent := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'grp01', 'claude', 'push', $2, $2) RETURNING id`, agent, now)
	child := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, relaunch_of, started_at, last_seen_at) VALUES ($1, 'grp02', 'claude', 'push', $2, $3, $3) RETURNING id`, agent, parent, now)
	thread := one(`INSERT INTO threads (subject, created_by, state, scope, owner_user_id) VALUES ('Grouped', $1, 'open', 'personal', $2) RETURNING id`, human, owner)
	origin := one(`INSERT INTO threads (subject, created_by, state, scope, owner_user_id) VALUES ('Spawn origin', $1, 'open', 'personal', $2) RETURNING id`, human, owner)
	exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, NULL, 'creator'), ($1, $3, $4, 'member')`, thread, human, agent, parent)
	exec(`INSERT INTO actions (type, target_session_id, requester_kind, requester_session_id, requester_handle, origin_thread_id, depth, state)
		VALUES ($1, $2, 'agent', $3, 'grp-agent@grp-box', $4, 1, 'done')`, domain.ActionTypeSessionSpawn, child, parent, origin)

	seedDeck := func(title string) int64 {
		deck := one(`INSERT INTO decks (thread_id, title, nature, audience, owner_agent, state, created_at) VALUES ($1, $2, 'decide', 'human', $3, 'ready', $4) RETURNING id`, thread, title, agent, now)
		file := one(`INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, created_by) VALUES ($1, 'shot.png', 'image/png', 1, $2, $3, $4) RETURNING id`, thread, strings.Repeat("a", 64), "grp/"+title, agent)
		block := one(`INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, owner_agent, updated_by, created_at, updated_at) VALUES ($1, $2, 1, 'text', '# Heading', 'to_review', 2, $3, $3, $3, $4, $4) RETURNING id`, deck, thread, agent, now)
		exec(`INSERT INTO blocks (deck_id, thread_id, position, type, attachment_id, caption, version, created_by, owner_agent, updated_by, created_at, updated_at) VALUES ($1, $2, 2, 'attachment', $3, 'shot', 1, $4, $4, $4, $5, $5)`, deck, thread, file, agent, now)
		exec(`INSERT INTO block_versions (block_id, version, operation, content, position, by_agent, at) VALUES ($1, 2, 'edit', '# Heading', 1, $2, $3)`, block, agent, now)
		exec(`INSERT INTO block_remarks (deck_id, thread_id, body, by_agent, at) VALUES ($1, $2, 'noted', $3, $4)`, deck, thread, human, now)
		return deck
	}
	first, second := seedDeck("First"), seedDeck("Second")
	ids := []int64{first, second}

	content := postgres.NewContentRepo(pool)
	alone := readDeckFacts(ctx, t, content, owner, ids)
	aloneFirst := readDeckFacts(ctx, t, content, owner, ids[:1])
	if len(alone.self) != 1 || len(alone.toReview) != 4 || len(alone.news) == 0 || len(alone.threads) != 2 || len(alone.turns) != 2 || len(alone.previews) != 4 {
		t.Fatalf("seeded deck facts = %+v", alone)
	}

	listCtx, listCounter := dbtrace.WithCounter(reqcache.WithDeckInbox(ctx))
	rows, err := content.ListDeckInboxRows(listCtx, owner, nil, nil, domain.DeckInboxScopeForYou)
	if err != nil || len(rows) != 2 {
		t.Fatalf("deck inbox rows = %+v (%v)", rows, err)
	}
	if got := readDeckFacts(listCtx, t, content, owner, ids); !reflect.DeepEqual(got, alone) {
		t.Fatalf("grouped deck facts = %+v, want %+v", got, alone)
	}
	if got := readDeckFacts(listCtx, t, content, owner, ids[:1]); !reflect.DeepEqual(got, aloneFirst) {
		t.Fatalf("grouped facts of one deck = %+v, want %+v", got, aloneFirst)
	}
	if listCounter.Count() != 2 {
		t.Fatalf("deck inbox and its facts issued %d statements, ceiling 2", listCounter.Count())
	}

	exec(`INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by, requested_at) VALUES ($1, 'repository', '/srv/grp', 'detected', $2, 'grp-owner@odea', $2)`, machine, now)
	exec(`INSERT INTO ignored_repositories (machine_id, key, ignored_by) VALUES ($1, '/srv/ignored', 'grp-owner@odea')`, machine)
	exec(`INSERT INTO installations (machine_id, tool, capabilities, measured_at) VALUES ($1, 'claude-code', '{"repositories":[]}'::jsonb, $2)`, machine, now)
	invCtx, invCounter := dbtrace.WithCounter(ctx)
	inventory, err := postgres.NewMachineRepo(pool).LoadRepoInventory(invCtx, owner)
	if err != nil || invCounter.Count() != 1 {
		t.Fatalf("repository inventory: %d statements (%v), ceiling 1", invCounter.Count(), err)
	}
	if len(inventory.Machines) != 1 || len(inventory.Choices) != 1 || len(inventory.Ignored) != 1 || len(inventory.Installations) != 1 ||
		inventory.Choices[0].State != "detected" || inventory.Choices[0].RequestedAt == nil || inventory.Installations[0].MeasuredAt == nil {
		t.Fatalf("repository inventory = %+v", inventory)
	}

	actCtx, actCounter := dbtrace.WithCounter(ctx)
	activity, err := postgres.NewMessagingRepo(pool).LoadThreadActivity(actCtx, owner, nil)
	if err != nil || actCounter.Count() != 1 {
		t.Fatalf("thread activity: %d statements (%v), ceiling 1", actCounter.Count(), err)
	}
	reached := map[int64]bool{}
	for _, n := range activity.Nodes {
		reached[n.ThreadID] = true
	}
	if len(activity.Sessions) != 2 || len(activity.Edges) != 1 || !reached[thread] || !reached[origin] {
		t.Fatalf("thread activity = %+v", activity)
	}
}
