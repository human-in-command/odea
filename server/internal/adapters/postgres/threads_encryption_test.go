package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	messagingports "odea/server/internal/ports/messaging"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
)

func TestThreadsEncryptionRoundTripRotationAndSearch(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 29, 2, 0, 0, 0, time.UTC)

	keyV1 := strings.Repeat("c3", 32)
	keyV2 := strings.Repeat("d4", 32)
	ringV1, err := domain.NewSecretKeyRingFromHex("v1", keyV1)
	if err != nil {
		t.Fatalf("ringV1: %v", err)
	}
	ringV2, err := domain.NewSecretKeyRingFromHex("v2", keyV2)
	if err != nil {
		t.Fatalf("ringV2: %v", err)
	}
	if err := ringV2.AddFormerKeys("v1:" + keyV1); err != nil {
		t.Fatalf("AddFormerKeys: %v", err)
	}

	userID := pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email, state)
		VALUES ('enc-thread-u', 'Enc Thread', 'enc-thread@example.test', 'active') RETURNING id
	`)
	machID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'enc-box', 'machine', $2) RETURNING id
	`, userID, now)
	agentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at)
		VALUES ($1, 'worker', 'codex', 'perso/odea', $2, $2) RETURNING id
	`, machID, now)

	msgV1 := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	orchV1 := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)

	const (
		subjMarker   = "CobaltLanternThreadSubject"
		goalMarker   = "CobaltLanternThreadGoal"
		quoteMarker  = "CobaltLanternHumanQuote"
		launchSubj   = "AmberCompassLaunchSubject"
		launchGoal   = "AmberCompassLaunchGoal"
		renameMarker = "SilverHarborRenamedSubject"
		newGoal      = "SilverHarborUpdatedGoal"
		concMarker   = "SilverHarborFinalConclusion"
	)

	created, err := msgV1.CreateThread(ctx, domain.Thread{
		Subject:     subjMarker,
		Goal:        goalMarker,
		HumanQuote:  quoteMarker,
		CreatedBy:   agentID,
		CreatedAt:   now,
		Scope:       domain.ThreadScopePersonal,
		OwnerUserID: &userID,
		Access:      domain.ThreadAccessFree,
	})
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}
	if created.Subject != subjMarker || created.Goal != goalMarker || created.HumanQuote != quoteMarker {
		t.Fatalf("CreateThread returned %+v", created)
	}

	actor := domain.Actor{Kind: domain.ActorSession, UserID: userID, AgentID: agentID}
	launchID, err := orchV1.CreateLaunchThread(ctx, userID, actor, launchSubj, launchGoal, domain.ThreadAccessInvitation, now)
	if err != nil {
		t.Fatalf("CreateLaunchThread: %v", err)
	}

	for _, id := range []int64{created.ID, launchID} {
		var rawSubj string
		var rawGoal, rawConc, rawQuote, keyID *string
		var rawVec string
		var marks []int64
		if err := pool.QueryRow(ctx, `
			SELECT subject, goal, conclusion, human_quote, content_key_id, search_vector::text, search_marks
			FROM threads WHERE id = $1
		`, id).Scan(&rawSubj, &rawGoal, &rawConc, &rawQuote, &keyID, &rawVec, &marks); err != nil {
			t.Fatalf("inspect raw thread %d: %v", id, err)
		}
		if keyID == nil || *keyID != "v1" || len(marks) == 0 {
			t.Fatalf("thread %d expected keyID=v1 and search_marks, got keyID=%v marks=%d", id, keyID, len(marks))
		}
		for _, marker := range []string{subjMarker, goalMarker, quoteMarker, launchSubj, launchGoal} {
			for col, raw := range map[string]string{
				"subject":       rawSubj,
				"goal":          derefOpt(rawGoal),
				"conclusion":    derefOpt(rawConc),
				"human_quote":   derefOpt(rawQuote),
				"search_vector": rawVec,
			} {
				if strings.Contains(strings.ToLower(raw), strings.ToLower(marker)) {
					t.Fatalf("thread %d %s leaked marker %q in raw DB: %q", id, col, marker, raw)
				}
			}
		}
	}

	msgV2 := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	contentV2 := postgres.NewContentRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	orchV2 := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	sessV2 := postgres.NewSessionRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	uiV2 := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)

	got, err := msgV2.GetThread(ctx, created.ID)
	if err != nil || got.Subject != subjMarker || got.Goal != goalMarker || got.HumanQuote != quoteMarker {
		t.Fatalf("GetThread = (%+v, %v)", got, err)
	}
	summary, err := contentV2.GetThreadSummary(ctx, created.ID)
	if err != nil || summary.Subject != subjMarker {
		t.Fatalf("GetThreadSummary = (%+v, %v)", summary, err)
	}
	subj, err := orchV2.GetThreadSubject(ctx, launchID)
	if err != nil || subj != launchSubj {
		t.Fatalf("GetThreadSubject = (%q, %v)", subj, err)
	}
	pulseRows, err := sessV2.ListPulseLaunchThreads(ctx, []int64{launchID})
	if err != nil || len(pulseRows) != 1 || pulseRows[0].Subject != launchSubj || derefOpt(pulseRows[0].Goal) != launchGoal {
		t.Fatalf("ListPulseLaunchThreads = (%+v, %v)", pulseRows, err)
	}
	overview, err := uiV2.ListOverviewThreads(ctx, userID, now.Add(-time.Hour), true)
	if err != nil || len(overview) < 2 {
		t.Fatalf("ListOverviewThreads = (%+v, %v)", overview, err)
	}
	openCards, err := uiV2.ListForYouOpenThreadCards(ctx, userID)
	if err != nil || len(openCards.Threads) < 2 {
		t.Fatalf("ListForYouOpenThreadCards = (%+v, %v)", openCards.Threads, err)
	}
	refs, err := uiV2.ResolveTextRefs(ctx, userID, uiports.UITextRefTargets{ThreadIDs: []int64{created.ID}})
	if err != nil || len(refs) != 1 || refs[0].Title != subjMarker {
		t.Fatalf("ResolveTextRefs = (%+v, %v)", refs, err)
	}

	if err := msgV2.RenameThreadSubject(ctx, created.ID, renameMarker); err != nil {
		t.Fatalf("RenameThreadSubject: %v", err)
	}
	if _, err := msgV2.ApplyThreadGoal(ctx, messagingports.ApplyThreadGoalInput{
		ThreadID:         created.ID,
		OwnerUserID:      &userID,
		Goal:             newGoal,
		ReviewedAt:       now.Add(time.Minute),
		ReviewedBy:       "worker@enc-box",
		SystemContent:    "Goal updated",
		BumpLastActivity: true,
	}); err != nil {
		t.Fatalf("ApplyThreadGoal: %v", err)
	}
	closed, err := msgV2.CloseThread(ctx, created.ID, agentID, string(domain.ThreadClosedReasonVoluntary), concMarker, now.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("CloseThread: %v", err)
	}
	if closed.Subject != renameMarker || closed.Goal != newGoal || closed.Conclusion != concMarker || closed.HumanQuote != quoteMarker {
		t.Fatalf("CloseThread returned %+v", closed)
	}
	var updatedKeyID *string
	if err := pool.QueryRow(ctx, `SELECT content_key_id FROM threads WHERE id = $1`, created.ID).Scan(&updatedKeyID); err != nil || updatedKeyID == nil || *updatedKeyID != "v2" {
		t.Fatalf("after v2 mutation content_key_id = %v (err=%v), want v2", updatedKeyID, err)
	}

	searchRepo := postgres.NewMemorySearchRepo(pool, ringV2)
	scope := memoryports.SearchScope{ThreadIDs: []int64{created.ID, launchID}}
	for _, word := range []string{renameMarker, newGoal, concMarker} {
		matches, err := searchRepo.FindMatches(ctx, scope, domain.MemorySearchQuery{
			Scope: domain.MemorySearchScopeThreads,
			Terms: []domain.MemorySearchTerm{{Words: []string{strings.ToLower(word)}}},
			Limit: 10,
		})
		if err != nil || len(matches) != 1 || matches[0].ID != created.ID {
			t.Fatalf("search %q = (%+v, %v), want thread %d", word, matches, err, created.ID)
		}
	}
	stale, err := searchRepo.FindMatches(ctx, scope, domain.MemorySearchQuery{
		Scope: domain.MemorySearchScopeThreads,
		Terms: []domain.MemorySearchTerm{{Words: []string{strings.ToLower(subjMarker)}}},
		Limit: 10,
	})
	if err != nil || len(stale) != 0 {
		t.Fatalf("stale search %q = (%+v, %v), want 0", subjMarker, stale, err)
	}
}

func derefOpt(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
