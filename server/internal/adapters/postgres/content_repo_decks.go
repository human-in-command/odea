package postgres

// ContentRepo decks: creation, reads with rounds and round advancement.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"time"
)

func (r *ContentRepo) CreateDeck(ctx context.Context, deck domain.Deck, pinned bool, actorLabel string, now time.Time) (domain.Deck, error) {
	q := QuerierFromContext(ctx, r.pool)
	nature := deck.Nature
	if nature == "" {
		nature = "read"
	}
	audience := deck.Audience
	if audience == "" {
		audience = "human"
	}
	choices := deck.Choices
	if len(choices) == 0 && nature == "decide" {
		choices = domain.DefaultDeckChoices()
	}
	var choiceJSON []byte
	if len(choices) > 0 {
		var err error
		choiceJSON, err = json.Marshal(choices)
		if err != nil {
			return domain.Deck{}, fmt.Errorf("marshal deck choices: %w", err)
		}
	}
	var pinnedAt *time.Time
	var pinnedBy *string
	if pinned {
		t := now
		pinnedAt = &t
		if actorLabel != "" {
			lbl := actorLabel
			pinnedBy = &lbl
		}
	}

	state := deck.State
	if state == "" {
		state = "ready"
	}
	round := deck.Round
	if round <= 0 {
		round = 1
	}
	readyAt := deck.ReadyAt
	readyBy := deck.ReadyBy
	readySession := deck.ReadySession
	if state == "ready" && readyAt == nil {
		t := now
		readyAt = &t
		if readyBy == nil {
			owner := deck.OwnerAgent
			readyBy = &owner
		}
		if readySession == nil {
			readySession = deck.CreatedSession
		}
	}

	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO decks (
			thread_id, title, owner_agent, created_session, created_at,
			nature, choice, audience, pinned_at, pinned_by,
			state, round, ready_at, ready_by, ready_session, reviewed_at, question
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
		RETURNING id
	`, deck.ThreadID, deck.Title, deck.OwnerAgent, deck.CreatedSession, now,
		nature, choiceJSON, audience, pinnedAt, pinnedBy,
		state, round, readyAt, readyBy, readySession, deck.ReviewedAt, deck.Question,
	).Scan(&id)
	if err != nil {
		return domain.Deck{}, fmt.Errorf("insert deck: %w", err)
	}
	return r.GetDeck(ctx, deck.ThreadID, id, false)
}

const getDeckSQL = `
		SELECT
			dk.id, dk.thread_id, ot.subject, dt.is_origin, dt.access_mode,
			dk.title, dk.owner_agent, dk.created_session,
			dk.created_at, dk.archived_at, dk.archived_by,
			dk.nature, dk.choice, dk.audience,
			COALESCE(dt.pinned_at, CASE WHEN dt.is_origin THEN dk.pinned_at END),
			COALESCE(dt.pinned_by, CASE WHEN dt.is_origin THEN dk.pinned_by END),
			dk.state, dk.round, dk.ready_at, dk.ready_by, dk.ready_session, dk.reviewed_at, dk.question,
			(SELECT d.id FROM documents d WHERE d.thread_id = dk.thread_id AND d.deck_id = dk.id ORDER BY d.id ASC LIMIT 1) AS legacy_document_id,
			a.name, m.name, a.agent_type, a.repo,
			s.code, s.role
		FROM decks dk
		JOIN deck_threads dt ON dt.deck_id = dk.id AND dt.thread_id = $1
		JOIN threads ot ON ot.id = dk.thread_id
		JOIN agents a ON a.id = dk.owner_agent
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = dk.created_session
		WHERE dk.id = $2
	`

func (r *ContentRepo) GetDeck(ctx context.Context, threadID, deckID int64, includeArchived bool) (domain.Deck, error) {
	out, err := r.getDeckRow(ctx, threadID, deckID)
	if err != nil {
		return domain.Deck{}, err
	}
	blocks, err := r.listDeckBlocks(ctx, threadID, deckID, includeArchived)
	if err != nil {
		return domain.Deck{}, err
	}
	out.Blocks = blocks
	globalRemarks, err := r.listDeckGlobalRemarks(ctx, deckID)
	if err != nil {
		return domain.Deck{}, err
	}
	out.GlobalRemarks = globalRemarks
	attachedThreads, err := r.ListDeckThreads(ctx, deckID)
	if err != nil {
		return domain.Deck{}, err
	}
	out.AttachedThreads = attachedThreads
	return out, nil
}

// getDeckRow reads the deck itself, without its blocks, remarks and threads.
func (r *ContentRepo) getDeckRow(ctx context.Context, threadID, deckID int64) (domain.Deck, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		out         domain.Deck
		choiceJSON  []byte
		archivedBy  *string
		pinnedBy    *string
		sessionCode *string
		sessionRole *string
	)
	err := q.QueryRow(ctx, getDeckSQL, threadID, deckID).Scan(
		&out.ID, &out.ThreadID, &out.OriginThreadSubject, &out.IsOrigin, &out.AccessMode,
		&out.Title, &out.OwnerAgent, &out.CreatedSession,
		&out.CreatedAt, &out.ArchivedAt, &archivedBy,
		&out.Nature, &choiceJSON, &out.Audience, &out.PinnedAt, &pinnedBy,
		&out.State, &out.Round, &out.ReadyAt, &out.ReadyBy, &out.ReadySession, &out.ReviewedAt, &out.Question,
		&out.LegacyDocumentID,
		&out.Owner.Name, &out.Owner.Machine, &out.Owner.AgentType, &out.Owner.Repo,
		&sessionCode, &sessionRole,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Deck{}, domain.ErrNotFound
		}
		return domain.Deck{}, fmt.Errorf("get deck (%d, %d): %w", threadID, deckID, err)
	}
	completeDeckRow(&out, sessionCode, sessionRole, archivedBy, pinnedBy, choiceJSON)
	return out, nil
}

// completeDeckRow fills the fields derived from the nullable columns of a deck.
func completeDeckRow(out *domain.Deck, sessionCode, sessionRole, archivedBy, pinnedBy *string, choiceJSON []byte) {
	out.OriginThreadID = out.ThreadID
	out.Owner.AgentID = out.OwnerAgent
	out.Owner.SessionID = out.CreatedSession
	if sessionCode != nil {
		out.Owner.SessionCode = *sessionCode
	}
	if sessionRole != nil {
		out.Owner.SessionRole = *sessionRole
	}
	if archivedBy != nil {
		out.ArchivedBy = *archivedBy
	}
	if pinnedBy != nil {
		out.PinnedBy = *pinnedBy
	}
	if len(choiceJSON) > 0 {
		_ = json.Unmarshal(choiceJSON, &out.Choices)
	}
	if len(out.Choices) == 0 && out.Nature == "decide" {
		out.Choices = domain.DefaultDeckChoices()
	}
}

// deckRoundSummaries builds one summary per round of the deck, dating each round's
// readiness and review from the deck's system messages.
func deckRoundSummaries(ctx context.Context, q Querier, deck domain.Deck, deckID int64) []domain.DeckRoundSummary {
	readyByRound := make(map[int]*time.Time)
	reviewedByRound := make(map[int]*time.Time)
	if rows, err := q.Query(ctx, `
		SELECT
			COALESCE((event_data->>'round')::int, 1) AS rnd,
			event_data->>'action' AS act,
			COALESCE((event_data->>'retours')::boolean, FALSE) OR COALESCE((event_data->>'fini')::boolean, FALSE)
			  OR COALESCE((event_data->>'feedback')::boolean, FALSE) OR COALESCE((event_data->>'done')::boolean, FALSE) AS is_review,
			created_at
		FROM messages
		WHERE thread_id IN (SELECT thread_id FROM deck_threads WHERE deck_id = $1)
		  AND kind = 'system'
		  AND event = 'document'
		  AND deleted_at IS NULL
		  AND COALESCE(event_data->>'document_id', event_data->>'document') = $2
		ORDER BY id ASC
	`, deckID, fmt.Sprintf("%d", deckID)); err == nil {
		for rows.Next() {
			var rnd int
			var act *string
			var isReview bool
			var at time.Time
			if rows.Scan(&rnd, &act, &isReview, &at) == nil && rnd >= 1 {
				t := at.UTC()
				if act != nil && *act == "ready" {
					readyByRound[rnd] = &t
				}
				if isReview {
					reviewedByRound[rnd] = &t
				}
			}
		}
		rows.Close()
	}
	rounds := make([]domain.DeckRoundSummary, 0, deck.Round)
	for n := 1; n <= deck.Round; n++ {
		s := domain.DeckRoundSummary{
			N:          n,
			ReadyAt:    readyByRound[n],
			ReviewedAt: reviewedByRound[n],
		}
		if n == deck.Round {
			if deck.ReadyAt != nil {
				s.ReadyAt = deck.ReadyAt
			}
			// the current round's review: the deck's last review, or this round's
			// review message, each only once the round is delivered (#136); none
			// for a draft above round 1 (#1915)
			s.ReviewedAt = domain.ReviewOfCurrentRound(deck.State, deck.Round, s.ReadyAt, s.ReviewedAt, deck.ReviewedAt)
		}
		rounds = append(rounds, s)
	}
	return rounds
}

// rewriteBlockForRound replaces a block's content with its latest version at or
// before targetRound; without a stored version the block is left untouched.
func rewriteBlockForRound(ctx context.Context, q Querier, b *domain.Block, targetRound int) {
	var (
		vVer     int
		vContent *string
		vAttID   *int64
		vCaption *string
		vPos     int
		vArch    bool
		vStatus  *string
		vAt      time.Time
	)
	vErr := q.QueryRow(ctx, `
		SELECT version, content, attachment_id, caption, position, archived, status, at
		FROM block_versions
		WHERE block_id = $1 AND round <= $2
		ORDER BY version DESC
		LIMIT 1
	`, b.ID, targetRound).Scan(&vVer, &vContent, &vAttID, &vCaption, &vPos, &vArch, &vStatus, &vAt)
	if vErr != nil {
		return
	}
	b.Version = vVer
	b.Content = vContent
	b.AttachmentID = vAttID
	b.Caption = vCaption
	b.Position = vPos
	b.Status = vStatus
	b.UpdatedAt = vAt
	if vArch {
		t := vAt
		b.ArchivedAt = &t
	} else {
		b.ArchivedAt = nil
	}
}

func remarksOfRound(remarks []domain.BlockRemark, round int) []domain.BlockRemark {
	out := make([]domain.BlockRemark, 0, len(remarks))
	for _, rm := range remarks {
		if max(rm.Round, 1) == round {
			out = append(out, rm)
		}
	}
	return out
}

func (r *ContentRepo) GetDeckForRound(ctx context.Context, threadID, deckID int64, includeArchived bool, requestedRound int) (domain.Deck, []domain.DeckRoundSummary, error) {
	deck, err := r.GetDeck(ctx, threadID, deckID, includeArchived)
	if err != nil {
		return domain.Deck{}, nil, err
	}
	if deck.Round <= 0 {
		deck.Round = 1
	}
	targetRound := requestedRound
	if targetRound <= 0 {
		targetRound = deck.Round
	}

	q := QuerierFromContext(ctx, r.pool)
	rounds := deckRoundSummaries(ctx, q, deck, deckID)

	var record *deckRoundRecord
	if targetRound < deck.Round {
		if record, err = loadDeckRoundRecord(ctx, q, deckID, targetRound); err != nil {
			return domain.Deck{}, nil, err
		}
	}
	if record != nil {
		current, err := r.listDeckBlocks(ctx, threadID, deckID, true)
		if err != nil {
			return domain.Deck{}, nil, err
		}
		if record.nature == "decide" && len(deck.Choices) == 0 {
			deck.Choices = domain.DefaultDeckChoices()
		}
		if deck.Blocks, err = recordedRoundBlocks(ctx, q, record, current, deck.Choices); err != nil {
			return domain.Deck{}, nil, err
		}
		deck.Title, deck.Question, deck.Nature = record.title, record.question, record.nature
		if deck.State == string(domain.DeckStateDraft) && targetRound == deck.Round-1 {
			humans, err := humanAuthors(ctx, q, current)
			if err != nil {
				return domain.Deck{}, nil, err
			}
			deck.Blocks = domain.WithReaderGestures(deck.Blocks, current, humans)
		}
	}

	filteredBlocks := make([]domain.Block, 0, len(deck.Blocks))
	for _, b := range deck.Blocks {
		if record == nil {
			if max(b.Round, 1) > targetRound {
				continue
			}
			if targetRound < deck.Round {
				rewriteBlockForRound(ctx, q, &b, targetRound)
			}
		}
		b.Remarks = remarksOfRound(b.Remarks, targetRound)
		filteredBlocks = append(filteredBlocks, b)
	}
	if targetRound < deck.Round {
		if err := applyRoundAnswers(ctx, q, deckID, targetRound, filteredBlocks); err != nil {
			return domain.Deck{}, nil, err
		}
	}
	deck.Blocks = filteredBlocks

	globalFiltered := make([]domain.BlockRemark, 0, len(deck.GlobalRemarks))
	for _, rm := range deck.GlobalRemarks {
		if domain.GlobalRemarkInRound(rm.Round, rm.ResolvedAt != nil, targetRound) {
			globalFiltered = append(globalFiltered, rm)
		}
	}
	deck.GlobalRemarks = globalFiltered
	return deck, rounds, nil
}

func (r *ContentRepo) OpenNextRoundIfReviewed(ctx context.Context, deckID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE decks SET round = round + 1, state = 'draft' WHERE id = $1 AND state = 'reviewed'
	`, deckID)
	if err != nil {
		return false, fmt.Errorf("open the next round of deck %d: %w", deckID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *ContentRepo) LockDeckVersion(ctx context.Context, deckID int64) (contentports.DeckVersion, error) {
	var v contentports.DeckVersion
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `SELECT 1 FROM decks WHERE id = $1 FOR UPDATE`, deckID); err != nil {
		return v, fmt.Errorf("lock deck %d: %w", deckID, err)
	}
	err := q.QueryRow(ctx, `
		SELECT d.state, d.round, d.audience = 'agents',
		       EXISTS (SELECT 1 FROM deck_reads r
		               WHERE r.deck_id = d.id AND r.seen_at > COALESCE(d.ready_at, d.created_at)),
		       EXISTS (SELECT 1 FROM block_versions bv
		               JOIN blocks b ON b.id = bv.block_id
		               JOIN agents a ON a.id = bv.by_agent
		               WHERE b.deck_id = d.id AND bv.round = d.round AND bv.operation = 'status'
		                 AND bv.at > COALESCE(d.ready_at, d.created_at)
		                 AND a.agent_type = 'human'
		                 AND COALESCE(bv.status, '') NOT IN ('', 'to_review', 'a_voir')),
		       EXISTS (SELECT 1 FROM block_remarks br
		               JOIN agents a ON a.id = br.by_agent
		               WHERE br.deck_id = d.id AND br.round = d.round AND a.agent_type = 'human')
		FROM decks d
		WHERE d.id = $1
	`, deckID).Scan(&v.State, &v.Round, &v.Seen.ForAgents, &v.Seen.Read, &v.Seen.HasChoice, &v.Seen.HasHumanRem)
	if err != nil {
		return v, fmt.Errorf("lock the version of deck %d: %w", deckID, err)
	}
	return v, nil
}

func (r *ContentRepo) AdvanceDeckToNextRound(ctx context.Context, deckID int64) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var newRound int
	if err := q.QueryRow(ctx, `
		UPDATE decks
		SET round = round + 1, state = 'draft'
		WHERE id = $1
		RETURNING round
	`, deckID).Scan(&newRound); err != nil {
		return 0, fmt.Errorf("advance deck %d round: %w", deckID, err)
	}
	return newRound, nil
}
