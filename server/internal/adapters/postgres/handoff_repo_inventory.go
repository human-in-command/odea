package postgres

// Handoff thread inventory: the structured open-thread inventory for a
// session and its read-outside SQL fragment.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"odea/server/internal/domain"
)

// threadReadOutsideSQL is true when someone else than the owner may read the
// thread: a team, a guest (an access not revoked can be extended), or another
// human, themselves or through an agent.
func threadReadOutsideSQL(thread, owner string) string {
	return `(
		           ` + thread + `.scope = 'team'
		           OR ` + thread + `.owner_user_id IS DISTINCT FROM ` + owner + `
		           OR EXISTS (
		               SELECT 1 FROM gateways gw
		               WHERE gw.thread_id = ` + thread + `.id AND gw.revoked_at IS NULL
		           )
		           OR EXISTS (
		               SELECT 1 FROM thread_participants op
		               JOIN agents oa ON oa.id = op.agent_id
		               JOIN machines om ON om.id = oa.machine_id
		               WHERE op.thread_id = ` + thread + `.id
		                 AND (oa.agent_type = 'guest'
		                      OR COALESCE(oa.user_id, om.owner_user_id) IS DISTINCT FROM ` + owner + `)
		           )
		       )`
}

// BuildSessionThreadInventory builds the structured open-thread inventory for
// sessionID (goals, participants, open requests, active wake-ups, pinned docs,
// and active docs), sorted from most recently active to oldest.
func (r *OrchestrationRepo) BuildSessionThreadInventory(
	ctx context.Context,
	sessionID, agentID int64,
	now time.Time,
) ([]domain.HandoffThreadInventory, error) {
	q := QuerierFromContext(ctx, r.pool)
	seeds, err := listInventoryThreadSeeds(ctx, q, r.crypto, sessionID)
	if err != nil {
		return nil, err
	}
	if len(seeds) == 0 {
		return nil, nil
	}
	lineage := collectInventoryLineage(ctx, q, sessionID)
	var ownerUserID int64
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(a.user_id, m.owner_user_id, 0)
		FROM agents a JOIN machines m ON m.id = a.machine_id
		WHERE a.id = $1
	`, agentID).Scan(&ownerUserID); err != nil {
		return nil, fmt.Errorf("read the owner of agent %d: %w", agentID, err)
	}
	out := make([]domain.HandoffThreadInventory, 0, len(seeds))
	for _, s := range seeds {
		la := s.lastActivityAt.UTC()
		inv := domain.HandoffThreadInventory{
			ID:             s.id,
			Subject:        s.subject,
			LastActivityAt: &la,
			ActivityLabel:  la.Format("02/01 15:04 UTC"),
			Goal:           strings.TrimSpace(s.goal),
			Outside:        s.outside,
		}
		loadInventoryParticipants(ctx, q, &inv, s.id, agentID, sessionID)
		if err := loadInventoryRequests(ctx, q, r.crypto, &inv, s, ownerUserID, agentID, sessionID, lineage); err != nil {
			inv.RequestsUnread = true
			slog.WarnContext(ctx, "handoff inventory: requests could not be read",
				slog.Int64("session", sessionID), slog.String("error", err.Error()))
		}
		loadInventoryWakeups(ctx, q, r.crypto, &inv, s.id)
		pinnedDeckIDs, err := r.loadInventoryPinnedDocs(ctx, q, &inv, s.id)
		if err != nil {
			return nil, err
		}
		if err := r.loadInventoryActiveDocs(ctx, q, &inv, s.id, pinnedDeckIDs); err != nil {
			return nil, err
		}
		loadInventoryAttachments(ctx, q, &inv, s.id)
		var stepsErr error
		inv.Steps, stepsErr = (&MessagingRepo{pool: r.pool, crypto: r.crypto}).ListThreadSteps(ctx, s.id)
		if inv.StepsUnread = stepsErr != nil; inv.StepsUnread {
			slog.WarnContext(ctx, "handoff inventory: steps could not be read",
				slog.Int64("session", sessionID), slog.String("error", stepsErr.Error()))
		}
		if err := applyInventoryGoalStaleness(ctx, q, &inv, s, now); err != nil {
			return nil, err
		}
		// A failed card read keeps the thread: the brief names what is missing.
		var openErr, correctedErr error
		inv.OpenCards, openErr = loadThreadOpenHumanCards(ctx, q, s.id, s.readsFrom, r.crypto)
		inv.CorrectedCards, correctedErr = loadThreadCorrectedCards(ctx, q, s.id, s.readsFrom, r.crypto)
		inv.OpenCardsUnread, inv.CorrectedCardsUnread = openErr != nil, correctedErr != nil
		if err := errors.Join(openErr, correctedErr); err != nil {
			slog.WarnContext(ctx, "handoff inventory: cards could not be read",
				slog.Int64("session", sessionID), slog.String("error", err.Error()))
		}
		out = append(out, inv)
	}
	return domain.SortHandoffThreads(out), nil
}

// handoffThreadSeed is an open thread seed for the session inventory.
type handoffThreadSeed struct {
	id             int64
	subject        string
	goal           string
	goalReviewedAt *time.Time
	createdAt      time.Time
	lastActivityAt time.Time
	readsFrom      int64
	outside        bool
}

// listInventoryThreadSeeds collects the session's open, non-archived threads.
func listInventoryThreadSeeds(ctx context.Context, q Querier, crypto contentCrypto, sessionID int64) ([]handoffThreadSeed, error) {
	tRows, err := q.Query(ctx, `
		SELECT DISTINCT ON (t.id)
		       t.id, t.subject, t.goal, t.content_key_id, t.goal_reviewed_at, t.created_at, t.last_activity_at,
		       COALESCE(tp.reads_from, 0),
		       `+threadReadOutsideSQL("t", "me.owner_user_id")+`
		FROM thread_participants tp
		JOIN threads t ON t.id = tp.thread_id
		JOIN agents ag ON ag.id = tp.agent_id
		JOIN machines me ON me.id = ag.machine_id
		WHERE tp.session_id = $1
		  AND t.state = 'open'
		  AND t.archived_at IS NULL
		ORDER BY t.id, tp.id DESC
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list open threads for inventory of session %d: %w", sessionID, err)
	}
	var seeds []handoffThreadSeed
	for tRows.Next() {
		var (
			sd    handoffThreadSeed
			goal  *string
			keyID *string
		)
		if err := tRows.Scan(&sd.id, &sd.subject, &goal, &keyID, &sd.goalReviewedAt, &sd.createdAt, &sd.lastActivityAt, &sd.readsFrom, &sd.outside); err != nil {
			tRows.Close()
			return nil, fmt.Errorf("scan inventory thread seed: %w", err)
		}
		if sd.subject, err = crypto.readThreadText(sd.id, "subject", keyID, sd.subject); err != nil {
			tRows.Close()
			return nil, fmt.Errorf("open thread %d subject: %w", sd.id, err)
		}
		if sd.goal, err = crypto.readOptionalThreadText(sd.id, "goal", keyID, goal); err != nil {
			tRows.Close()
			return nil, fmt.Errorf("open thread %d goal: %w", sd.id, err)
		}
		seeds = append(seeds, sd)
	}
	if err := tRows.Err(); err != nil {
		tRows.Close()
		return nil, fmt.Errorf("iterate inventory thread seeds: %w", err)
	}
	tRows.Close()
	return seeds, nil
}

// collectInventoryLineage collects the session's relaunch lineage for
// attributing outgoing requests.
func collectInventoryLineage(ctx context.Context, q Querier, sessionID int64) map[int64]bool {
	lineage := map[int64]bool{sessionID: true}
	lRows, lErr := q.Query(ctx, `
		WITH RECURSIVE lin(sid, depth) AS (
			SELECT id, 0 FROM sessions WHERE id = $1
			UNION
			SELECT s.relaunch_of, l.depth + 1
			FROM lin l
			JOIN sessions s ON s.id = l.sid
			WHERE s.relaunch_of IS NOT NULL AND l.depth < 20
		)
		SELECT sid FROM lin
	`, sessionID)
	if lErr != nil {
		return lineage
	}
	for lRows.Next() {
		var sid int64
		if lRows.Scan(&sid) == nil {
			lineage[sid] = true
		}
	}
	lRows.Close()
	return lineage
}

// loadInventoryParticipants fills the other participants and alone check.
func loadInventoryParticipants(ctx context.Context, q Querier, inv *domain.HandoffThreadInventory, threadID, agentID, sessionID int64) {
	pRows, pErr := q.Query(ctx, `
		SELECT tp.agent_id, tp.session_id, a.name, COALESCE(m.name, ''),
		       COALESCE(sess.role, '')
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions sess ON sess.id = tp.session_id
		WHERE tp.thread_id = $1
		ORDER BY tp.id ASC
	`, threadID)
	if pErr != nil {
		return
	}
	var others []string
	for pRows.Next() {
		var (
			pAgentID   int64
			pSessionID *int64
			aName      string
			mName      string
			sRole      string
		)
		if pRows.Scan(&pAgentID, &pSessionID, &aName, &mName, &sRole) != nil {
			continue
		}
		if pAgentID == agentID && pSessionID != nil && *pSessionID == sessionID {
			continue
		}
		handle := aName
		if mName != "" {
			handle = aName + "@" + mName
		}
		if pSessionID != nil && strings.TrimSpace(sRole) != "" {
			handle = handle + "#" + strings.TrimSpace(sRole)
		}
		others = append(others, handle)
	}
	pRows.Close()
	inv.Participants = others
	inv.Alone = len(others) == 0
}

// loadInventoryRequests fills open requests for me and from my lineage.
// ownerUserID is who reads the brief: authors are named as they may read them.
func loadInventoryRequests(ctx context.Context, q Querier, crypto contentCrypto, inv *domain.HandoffThreadInventory, seed handoffThreadSeed, ownerUserID, agentID, sessionID int64, lineage map[int64]bool) error {
	forMe, err := loadOpenRequestResumes(ctx, q, crypto, ownerUserID, seed.id,
		`rs.agent_id = $3 AND (rs.session_id IS NULL OR rs.session_id = $4)`,
		[]any{seed.id, seed.readsFrom, agentID, sessionID})
	if err != nil {
		return err
	}
	inv.RequestsForMe = forMe
	lineageIDs := slices.Collect(maps.Keys(lineage))
	rows, err := q.Query(ctx, `
		SELECT m.id,
		       COALESCE(ta.name || CASE WHEN tmach.name IS NOT NULL AND tmach.name <> '' THEN '@' || tmach.name ELSE '' END, '?')
		FROM messages m
		JOIN request_statuses rs ON rs.message_id = m.id
		LEFT JOIN agents ta ON ta.id = rs.agent_id
		LEFT JOIN machines tmach ON tmach.id = ta.machine_id
		WHERE m.thread_id = $1
		  AND m.kind = 'request'
		  AND m.id >= $2
		  AND m.author_session = ANY($3::bigint[])
		  AND m.deleted_at IS NULL
		  AND m.archived_at IS NULL
		  AND m.withdrawn_at IS NULL
		  AND `+openRequestRowSQL("m", "rs")+`
		ORDER BY m.id DESC
		LIMIT 40
	`, seed.id, seed.readsFrom, lineageIDs)
	if err != nil {
		return fmt.Errorf("list requests from the lineage in thread %d: %w", seed.id, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			msgID  int64
			target string
		)
		if err := rows.Scan(&msgID, &target); err != nil {
			return fmt.Errorf("scan request from the lineage in thread %d: %w", seed.id, err)
		}
		if n := len(inv.RequestsFromMe); n > 0 && inv.RequestsFromMe[n-1].ID == msgID {
			inv.RequestsFromMe[n-1].WaitingOn = append(inv.RequestsFromMe[n-1].WaitingOn, target)
			continue
		}
		inv.RequestsFromMe = append(inv.RequestsFromMe, domain.HandoffRequestSummary{ID: msgID, WaitingOn: []string{target}})
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate requests from the lineage in thread %d: %w", seed.id, err)
	}
	return nil
}

// loadInventoryWakeups fills the active scheduled wake-ups of a thread.
func loadInventoryWakeups(ctx context.Context, querier Querier, crypto contentCrypto, inv *domain.HandoffThreadInventory, threadID int64) {
	wRows, wErr := querier.Query(ctx, `
		SELECT number, body, content_key_id, next_fire_at, interval_seconds, days
		FROM wakeups
		WHERE thread_id = $1 AND state = 'active'
		ORDER BY number ASC
	`, threadID)
	if wErr != nil {
		return
	}
	for wRows.Next() {
		var (
			num         int
			body        string
			keyID       *string
			nextFireAt  *time.Time
			intervalSec *int
			days        *string
		)
		if wRows.Scan(&num, &body, &keyID, &nextFireAt, &intervalSec, &days) != nil {
			continue
		}
		plainBody, openErr := crypto.readContentText(domain.ThreadContentScope("wakeups", "body", threadID), keyID, body)
		if openErr != nil {
			continue
		}
		inv.Wakeups = append(inv.Wakeups, domain.HandoffWakeupSummary{
			Number:   num,
			NextFire: inventoryWakeupNextLabel(nextFireAt),
			Cadence:  inventoryWakeupCadence(intervalSec, days),
			Text:     plainBody,
		})
	}
	wRows.Close()
}

// inventoryWakeupNextLabel formats a wake-up's next fire time.
func inventoryWakeupNextLabel(nextFireAt *time.Time) string {
	if nextFireAt != nil {
		return nextFireAt.UTC().Format("02/01 15:04 UTC")
	}
	return "?"
}

// inventoryWakeupCadence describes a wake-up's cadence from its interval/days.
func inventoryWakeupCadence(intervalSec *int, days *string) string {
	if intervalSec != nil && *intervalSec > 0 {
		if *intervalSec%3600 == 0 {
			return fmt.Sprintf("every %dh", *intervalSec/3600)
		}
		return fmt.Sprintf("every %dm", *intervalSec/60)
	}
	if days != nil && strings.TrimSpace(*days) != "" {
		return "days " + strings.TrimSpace(*days)
	}
	return "once"
}

// loadInventoryPinnedDocs fills pinned documents/decks and returns their deck ids.
func (r *OrchestrationRepo) loadInventoryPinnedDocs(ctx context.Context, q Querier, inv *domain.HandoffThreadInventory, threadID int64) (map[int64]bool, error) {
	pinnedDeckIDs := make(map[int64]bool)
	pinRows, pinErr := q.Query(ctx, `
		SELECT d.id, d.thread_id, d.title, d.content_key_id, d.round, doc.id,
		       COALESCE(doc.created_at,
		                (SELECT MAX(b.updated_at) FROM blocks b WHERE b.deck_id = d.id AND b.archived_at IS NULL),
		                d.ready_at, d.created_at) AS doc_date
		FROM deck_threads dt
		JOIN decks d ON d.id = dt.deck_id
		LEFT JOIN LATERAL (
			SELECT id, created_at FROM documents
			WHERE deck_id = d.id AND archived_at IS NULL
			ORDER BY id DESC LIMIT 1
		) doc ON true
		WHERE dt.thread_id = $1
		  AND dt.pinned_at IS NOT NULL
		  AND d.archived_at IS NULL
		ORDER BY dt.pinned_at DESC, d.id DESC
	`, threadID)
	if pinErr != nil {
		return pinnedDeckIDs, nil
	}
	defer pinRows.Close()
	for pinRows.Next() {
		var (
			deckID       int64
			deckThreadID int64
			title        string
			deckKeyID    *string
			round        int
			docID        *int64
			docDate      *time.Time
		)
		if pinRows.Scan(&deckID, &deckThreadID, &title, &deckKeyID, &round, &docID, &docDate) != nil {
			continue
		}
		var err error
		if title, err = r.crypto.openText("decks", "title", deckThreadID, deckKeyID, title); err != nil {
			return nil, fmt.Errorf("decrypt pinned deck %d title: %w", deckID, err)
		}
		pinnedDeckIDs[deckID] = true
		if round < 1 {
			round = 1
		}
		inv.PinnedDocs = append(inv.PinnedDocs, inventoryPinnedDoc(deckID, title, round, docID, docDate))
	}
	return pinnedDeckIDs, nil
}

// inventoryPinnedDoc builds the summary for a pinned document or deck.
func inventoryPinnedDoc(deckID int64, title string, round int, docID *int64, docDate *time.Time) domain.HandoffDocSummary {
	if docID != nil {
		return domain.HandoffDocSummary{
			ID:        *docID,
			Kind:      "doc",
			Title:     title,
			Version:   round,
			DateLabel: handoffDocDateLabel(docDate),
		}
	}
	return domain.HandoffDocSummary{
		ID:        deckID,
		Kind:      "deck",
		Title:     title,
		Version:   round,
		DateLabel: handoffDocDateLabel(docDate),
	}
}

// loadInventoryActiveDocs fills active non-pinned documents and decision decks.
func (r *OrchestrationRepo) loadInventoryActiveDocs(ctx context.Context, q Querier, inv *domain.HandoffThreadInventory, threadID int64, pinnedDeckIDs map[int64]bool) error {
	dRows, dErr := q.Query(ctx, `
		SELECT doc.id, doc.thread_id, doc.title, doc.content_key_id, doc.deck_id, COALESCE(d.audience, 'human'), doc.created_at AS doc_date
		FROM documents doc
		LEFT JOIN decks d ON d.id = doc.deck_id
		LEFT JOIN deck_threads dt ON dt.deck_id = doc.deck_id AND dt.thread_id = $1
		WHERE (doc.thread_id = $1 OR dt.thread_id = $1)
		  AND doc.archived_at IS NULL
		  AND (d.id IS NULL OR d.archived_at IS NULL)
		ORDER BY doc.id DESC
		LIMIT 8
	`, threadID)
	if dErr == nil {
		for dRows.Next() {
			var (
				docID       int64
				docThreadID int64
				title       string
				docKeyID    *string
				deckID      *int64
				audience    string
				docDate     *time.Time
			)
			if dRows.Scan(&docID, &docThreadID, &title, &docKeyID, &deckID, &audience, &docDate) != nil {
				continue
			}
			if deckID != nil && pinnedDeckIDs[*deckID] {
				continue
			}
			var err error
			if title, err = r.crypto.openText("documents", "title", docThreadID, docKeyID, title); err != nil {
				dRows.Close()
				return fmt.Errorf("decrypt active document %d title: %w", docID, err)
			}
			kind := "doc"
			if audience == "agents" {
				kind = "note"
			}
			inv.ActiveDocs = append(inv.ActiveDocs, domain.HandoffDocSummary{
				ID:        docID,
				Kind:      kind,
				Title:     title,
				DateLabel: handoffDocDateLabel(docDate),
			})
		}
		dRows.Close()
	}
	return r.loadInventoryDecisionDecks(ctx, q, inv, threadID)
}

// loadInventoryDecisionDecks fills active decision decks (including attached).
func (r *OrchestrationRepo) loadInventoryDecisionDecks(ctx context.Context, q Querier, inv *domain.HandoffThreadInventory, threadID int64) error {
	dkRows, dkErr := q.Query(ctx, `
		SELECT d.id, d.thread_id, d.title, d.content_key_id,
		       COALESCE((SELECT MAX(b.updated_at) FROM blocks b WHERE b.deck_id = d.id AND b.archived_at IS NULL),
		                d.ready_at, d.created_at) AS doc_date
		FROM deck_threads dt
		JOIN decks d ON d.id = dt.deck_id
		WHERE dt.thread_id = $1
		  AND d.archived_at IS NULL
		  AND dt.pinned_at IS NULL
		  AND d.nature = 'decide'
		ORDER BY d.id DESC
		LIMIT 8
	`, threadID)
	if dkErr != nil {
		return nil
	}
	defer dkRows.Close()
	for dkRows.Next() {
		var (
			deckID       int64
			deckThreadID int64
			title        string
			deckKeyID    *string
			docDate      *time.Time
		)
		if dkRows.Scan(&deckID, &deckThreadID, &title, &deckKeyID, &docDate) != nil {
			continue
		}
		var err error
		if title, err = r.crypto.openText("decks", "title", deckThreadID, deckKeyID, title); err != nil {
			return fmt.Errorf("decrypt active decision deck %d title: %w", deckID, err)
		}
		inv.ActiveDocs = append(inv.ActiveDocs, domain.HandoffDocSummary{
			ID:        deckID,
			Kind:      "deck",
			Title:     title,
			DateLabel: handoffDocDateLabel(docDate),
		})
	}
	return nil
}

// loadInventoryAttachments fills the thread's unarchived attachments.
func loadInventoryAttachments(ctx context.Context, q Querier, inv *domain.HandoffThreadInventory, threadID int64) {
	attRows, attErr := q.Query(ctx, `
		SELECT att.id, att.name, att.content_key_id, att.content_type, att.size_bytes, `+uploadMessageSQL+`
		FROM attachments att
		WHERE att.thread_id = $1
		  AND att.archived_at IS NULL
		ORDER BY att.id DESC
		LIMIT 20
	`, threadID)
	if attErr != nil {
		return
	}
	for attRows.Next() {
		var att domain.HandoffAttachment
		if attRows.Scan(&att.ID, &att.Name, &att.ContentKeyID, &att.ContentType, &att.SizeBytes, &att.MessageID) != nil {
			continue
		}
		inv.Attachments = append(inv.Attachments, att)
	}
	attRows.Close()
}

// applyInventoryGoalStaleness applies the single-source goal staleness rule.
func applyInventoryGoalStaleness(ctx context.Context, q Querier, inv *domain.HandoffThreadInventory, seed handoffThreadSeed, now time.Time) error {
	// Goal staleness: single source of truth (goal_reviewed_at) and pure domain rule.
	reviewedAt := domain.GoalReviewedAt(inv.Goal, seed.goalReviewedAt, seed.createdAt)
	if reviewedAt == nil {
		return nil
	}
	var msgsSince int
	if err := q.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM messages
		WHERE thread_id = $1
		  AND created_at > $2
		  AND kind <> 'system'
		  AND deleted_at IS NULL
		  AND archived_at IS NULL
	`, seed.id, *reviewedAt).Scan(&msgsSince); err != nil {
		return fmt.Errorf("count messages since goal review for thread %d: %w", seed.id, err)
	}
	inv.GoalDate = domain.GoalShortDate(reviewedAt)
	inv.GoalStale = domain.GoalIsStale(inv.Goal, reviewedAt, msgsSince, now)
	return nil
}
