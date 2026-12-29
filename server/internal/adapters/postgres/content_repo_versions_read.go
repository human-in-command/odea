package postgres

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type wantedVersionDeck struct {
	deckID     int64
	threadID   int64
	round      int
	underDraft bool
	hasRecord  bool
	panels     []deckRoundPanel
}

type versionReadPlaced struct {
	deckID   int64
	round    int
	blockID  int64
	version  int
	position int
	panelID  *int64
	choices  []byte
	recorded int
}

func (r *ContentRepo) ListVersionsRead(ctx context.Context, rounds map[int64]int) (map[int64]domain.Deck, error) {
	if len(rounds) == 0 {
		return map[int64]domain.Deck{}, nil
	}
	deckIDs := slices.Sorted(maps.Keys(rounds))
	asked := make([]int, len(deckIDs))
	for i, id := range deckIDs {
		asked[i] = rounds[id]
	}
	querier := QuerierFromContext(ctx, r.pool)
	out, wanted, err := r.loadWantedVersionDecks(ctx, querier, deckIDs, asked)
	if err != nil {
		return nil, err
	}
	placed, err := r.resolvePlacedVersionBlocks(ctx, querier, wanted)
	if err != nil {
		return nil, err
	}
	if len(placed) == 0 {
		return out, nil
	}
	if err := r.hydratePlacedVersionBlocks(ctx, querier, placed, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *ContentRepo) loadWantedVersionDecks(ctx context.Context, querier Querier, deckIDs []int64, asked []int) (map[int64]domain.Deck, []wantedVersionDeck, error) {
	rows, err := querier.Query(ctx, `
		SELECT d.id, d.thread_id, q.round, d.choice, d.title, d.question, d.content_key_id,
		       COALESCE(r.nature, d.nature) AS nature,
		       d.state = 'draft' AND q.round = d.round - 1 AS under_draft,
		       r.title, r.question, r.panels, r.content_key_id
		FROM unnest($1::bigint[], $2::int[]) AS q(deck_id, round)
		JOIN decks d ON d.id = q.deck_id
		LEFT JOIN deck_rounds r ON r.deck_id = d.id AND r.round = q.round
		ORDER BY d.id
	`, deckIDs, asked)
	if err != nil {
		return nil, nil, fmt.Errorf("list versions read: %w", err)
	}
	defer rows.Close()

	out := make(map[int64]domain.Deck, len(deckIDs))
	wanted := make([]wantedVersionDeck, 0, len(deckIDs))
	for rows.Next() {
		deck, wantedDeck, err := r.scanWantedVersionDeck(rows)
		if err != nil {
			return nil, nil, err
		}
		out[wantedDeck.deckID] = deck
		wanted = append(wanted, wantedDeck)
	}
	return out, wanted, rows.Err()
}

func (r *ContentRepo) scanWantedVersionDeck(rows pgx.Rows) (domain.Deck, wantedVersionDeck, error) {
	var (
		wantedDeck                    wantedVersionDeck
		deck                          domain.Deck
		deckChoices                   []byte
		nowTitle                      string
		nowQuestion                   *string
		deckKeyID                     *string
		recTitle, recQuestion, recKey *string
		recPanels                     []byte
	)
	if err := rows.Scan(
		&wantedDeck.deckID, &wantedDeck.threadID, &wantedDeck.round, &deckChoices, &nowTitle, &nowQuestion, &deckKeyID,
		&deck.Nature, &wantedDeck.underDraft, &recTitle, &recQuestion, &recPanels, &recKey,
	); err != nil {
		return deck, wantedDeck, fmt.Errorf("scan version read deck: %w", err)
	}
	deck.ID = wantedDeck.deckID
	var err error
	if deckChoices, err = r.crypto.openOptJSON("decks", "choice", wantedDeck.threadID, deckKeyID, deckChoices); err != nil {
		return deck, wantedDeck, fmt.Errorf("decrypt deck %d choice: %w", wantedDeck.deckID, err)
	}
	if len(deckChoices) > 0 {
		if err := json.Unmarshal(deckChoices, &deck.Choices); err != nil {
			return deck, wantedDeck, fmt.Errorf("decode deck %d choice: %w", wantedDeck.deckID, err)
		}
	}
	if deck.Nature == "decide" && len(deck.Choices) == 0 {
		deck.Choices = domain.DefaultDeckChoices()
	}
	if len(recPanels) > 0 {
		err = r.decodeRecordedVersionMeta(&wantedDeck, &deck, recTitle, recQuestion, recPanels, recKey)
	} else {
		err = r.decodeLiveVersionMeta(wantedDeck, &deck, nowTitle, nowQuestion, deckKeyID)
	}
	return deck, wantedDeck, err
}

func (r *ContentRepo) decodeRecordedVersionMeta(wantedDeck *wantedVersionDeck, deck *domain.Deck, recTitle, recQuestion *string, recPanels []byte, recKey *string) error {
	var err error
	wantedDeck.hasRecord = true
	if recTitle != nil {
		if deck.Title, err = r.crypto.openText("deck_rounds", "title", wantedDeck.threadID, recKey, *recTitle); err != nil {
			return fmt.Errorf("decrypt round %d title of deck %d: %w", wantedDeck.round, wantedDeck.deckID, err)
		}
	}
	if deck.Question, err = r.crypto.openOptText("deck_rounds", "question", wantedDeck.threadID, recKey, recQuestion); err != nil {
		return fmt.Errorf("decrypt round %d question of deck %d: %w", wantedDeck.round, wantedDeck.deckID, err)
	}
	plainPanels, err := r.crypto.openOptJSON("deck_rounds", "panels", wantedDeck.threadID, recKey, recPanels)
	if err != nil {
		return fmt.Errorf("decrypt round %d panels of deck %d: %w", wantedDeck.round, wantedDeck.deckID, err)
	}
	if err := json.Unmarshal(plainPanels, &wantedDeck.panels); err != nil {
		return fmt.Errorf("decode round %d panels of deck %d: %w", wantedDeck.round, wantedDeck.deckID, err)
	}
	return nil
}

func (r *ContentRepo) decodeLiveVersionMeta(wantedDeck wantedVersionDeck, deck *domain.Deck, nowTitle string, nowQuestion, deckKeyID *string) error {
	var err error
	if deck.Title, err = r.crypto.openText("decks", "title", wantedDeck.threadID, deckKeyID, nowTitle); err != nil {
		return fmt.Errorf("decrypt deck %d title: %w", wantedDeck.deckID, err)
	}
	if deck.Question, err = r.crypto.openOptText("decks", "question", wantedDeck.threadID, deckKeyID, nowQuestion); err != nil {
		return fmt.Errorf("decrypt deck %d question: %w", wantedDeck.deckID, err)
	}
	return nil
}

func (r *ContentRepo) resolvePlacedVersionBlocks(ctx context.Context, querier Querier, wanted []wantedVersionDeck) ([]versionReadPlaced, error) {
	underDraftDeckIDs, unrecordedDeckIDs, unrecordedRounds := partitionWantedVersionDecks(wanted)

	humanArchived := map[int64]bool{}
	humanLiveByDeck := map[int64][]versionReadPlaced{}
	if len(underDraftDeckIDs) > 0 {
		if err := r.loadUnderDraftHumanGestures(ctx, querier, underDraftDeckIDs, humanArchived, humanLiveByDeck); err != nil {
			return nil, err
		}
	}

	placed := collectRecordedPlacedBlocks(wanted, humanArchived, humanLiveByDeck)
	if len(unrecordedDeckIDs) > 0 {
		legacy, err := r.loadUnrecordedRoundBlocks(ctx, querier, unrecordedDeckIDs, unrecordedRounds)
		if err != nil {
			return nil, err
		}
		placed = append(placed, legacy...)
	}

	slices.SortFunc(placed, func(left, right versionReadPlaced) int {
		return cmp.Or(
			cmp.Compare(left.deckID, right.deckID),
			cmp.Compare(left.position, right.position),
			cmp.Compare(left.blockID, right.blockID),
		)
	})
	return placed, nil
}

func partitionWantedVersionDecks(wanted []wantedVersionDeck) (underDraft, unrecorded []int64, unrecordedRounds []int) {
	for _, wantedDeck := range wanted {
		if wantedDeck.hasRecord && wantedDeck.underDraft {
			underDraft = append(underDraft, wantedDeck.deckID)
		}
		if !wantedDeck.hasRecord {
			unrecorded = append(unrecorded, wantedDeck.deckID)
			unrecordedRounds = append(unrecordedRounds, wantedDeck.round)
		}
	}
	return underDraft, unrecorded, unrecordedRounds
}

func collectRecordedPlacedBlocks(wanted []wantedVersionDeck, humanArchived map[int64]bool, humanLiveByDeck map[int64][]versionReadPlaced) []versionReadPlaced {
	var placed []versionReadPlaced
	for _, wantedDeck := range wanted {
		if !wantedDeck.hasRecord {
			continue
		}
		seen := make(map[int64]bool, len(wantedDeck.panels))
		for _, panel := range wantedDeck.panels {
			seen[panel.ID] = true
			if wantedDeck.underDraft && humanArchived[panel.ID] {
				continue
			}
			placed = append(placed, versionReadPlaced{
				deckID:   wantedDeck.deckID,
				round:    wantedDeck.round,
				blockID:  panel.ID,
				version:  panel.Version,
				position: panel.Position,
				panelID:  panel.PanelID,
				choices:  panel.storedChoices(),
				recorded: panel.Version,
			})
		}
		if !wantedDeck.underDraft {
			continue
		}
		for _, extra := range humanLiveByDeck[wantedDeck.deckID] {
			if seen[extra.blockID] {
				continue
			}
			extra.round = wantedDeck.round
			placed = append(placed, extra)
		}
	}
	return placed
}

func (r *ContentRepo) loadUnderDraftHumanGestures(ctx context.Context, querier Querier, deckIDs []int64, humanArchived map[int64]bool, humanLiveByDeck map[int64][]versionReadPlaced) error {
	rows, err := querier.Query(ctx, `
		SELECT x.id
		FROM blocks x
		JOIN agents ha ON ha.id = x.archived_by
		WHERE x.deck_id = ANY($1::bigint[]) AND x.archived_at IS NOT NULL AND ha.agent_type = 'human'
	`, deckIDs)
	if err != nil {
		return fmt.Errorf("load human-archived blocks: %w", err)
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("scan human-archived block: %w", err)
		}
		humanArchived[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate human-archived blocks: %w", err)
	}

	liveRows, err := querier.Query(ctx, `
		SELECT b.deck_id, b.thread_id, b.id, b.version, b.position, b.panel_id, b.choices, b.content_key_id
		FROM blocks b
		JOIN agents ha ON ha.id = b.created_by AND ha.agent_type = 'human'
		WHERE b.deck_id = ANY($1::bigint[]) AND b.archived_at IS NULL
	`, deckIDs)
	if err != nil {
		return fmt.Errorf("load human-created live blocks: %w", err)
	}
	defer liveRows.Close()
	for liveRows.Next() {
		var (
			placedRow versionReadPlaced
			threadID  int64
			keyID     *string
		)
		if err := liveRows.Scan(&placedRow.deckID, &threadID, &placedRow.blockID, &placedRow.version, &placedRow.position, &placedRow.panelID, &placedRow.choices, &keyID); err != nil {
			return fmt.Errorf("scan human-created live block: %w", err)
		}
		if placedRow.choices, err = r.crypto.openOptJSON("blocks", "choices", threadID, keyID, placedRow.choices); err != nil {
			return fmt.Errorf("decrypt live block %d choices: %w", placedRow.blockID, err)
		}
		placedRow.recorded = placedRow.version
		humanLiveByDeck[placedRow.deckID] = append(humanLiveByDeck[placedRow.deckID], placedRow)
	}
	return liveRows.Err()
}

func (r *ContentRepo) loadUnrecordedRoundBlocks(ctx context.Context, querier Querier, deckIDs []int64, rounds []int) ([]versionReadPlaced, error) {
	rows, err := querier.Query(ctx, `
		SELECT w.deck_id, w.round, b.thread_id, b.id, v.version, v.position, b.panel_id, b.choices, b.content_key_id
		FROM unnest($1::bigint[], $2::int[]) AS w(deck_id, round)
		JOIN blocks b ON b.deck_id = w.deck_id
		JOIN LATERAL (
			SELECT version, position, archived FROM block_versions
			WHERE block_id = b.id AND round <= w.round ORDER BY version DESC LIMIT 1
		) v ON NOT v.archived
	`, deckIDs, rounds)
	if err != nil {
		return nil, fmt.Errorf("load unrecorded round blocks: %w", err)
	}
	defer rows.Close()

	var out []versionReadPlaced
	for rows.Next() {
		var (
			placedRow versionReadPlaced
			threadID  int64
			keyID     *string
		)
		if err := rows.Scan(&placedRow.deckID, &placedRow.round, &threadID, &placedRow.blockID, &placedRow.version, &placedRow.position, &placedRow.panelID, &placedRow.choices, &keyID); err != nil {
			return nil, fmt.Errorf("scan unrecorded round block: %w", err)
		}
		if placedRow.choices, err = r.crypto.openOptJSON("blocks", "choices", threadID, keyID, placedRow.choices); err != nil {
			return nil, fmt.Errorf("decrypt block %d choices: %w", placedRow.blockID, err)
		}
		out = append(out, placedRow)
	}
	return out, rows.Err()
}

func (r *ContentRepo) hydratePlacedVersionBlocks(ctx context.Context, querier Querier, placed []versionReadPlaced, out map[int64]domain.Deck) error {
	count := len(placed)
	ords := make([]int, count)
	deckIDs := make([]int64, count)
	rounds := make([]int, count)
	blockIDs := make([]int64, count)
	versions := make([]int, count)
	for i, item := range placed {
		ords[i], deckIDs[i], rounds[i], blockIDs[i], versions[i] = i, item.deckID, item.round, item.blockID, item.version
	}
	rows, err := querier.Query(ctx, `
		SELECT p.ord, b.type, b.thread_id, v.content, v.caption, v.content_key_id, v.attachment_id,
		       att.thread_id, att.name, att.content_type, att.size_bytes, att.content_key_id,
		       CASE WHEN a.block_id IS NOT NULL THEN a.status ELSE v.status END,
		       (SELECT MIN(e.version) FROM block_versions e
		        WHERE e.block_id = p.block_id AND e.version > p.version AND e.operation = 'edit'),
		       COALESCE(a.by_agent, c.by_agent), COALESCE(a.at, c.at, v.at), COALESCE(ag.agent_type, c.agent_type)
		FROM unnest($1::int[], $2::bigint[], $3::int[], $4::bigint[], $5::int[]) AS p(ord, deck_id, round, block_id, version)
		LEFT JOIN blocks b ON b.id = p.block_id
		LEFT JOIN block_versions v ON v.block_id = p.block_id AND v.version = p.version
		LEFT JOIN attachments att ON att.id = v.attachment_id
		LEFT JOIN LATERAL (
			SELECT x.block_id, x.status, x.by_agent, x.at FROM deck_round_answers x
			WHERE x.deck_id = p.deck_id AND x.round = p.round AND x.block_id = p.block_id
			ORDER BY x.at DESC LIMIT 1
		) a ON TRUE
		LEFT JOIN agents ag ON ag.id = a.by_agent
		LEFT JOIN LATERAL (
			SELECT s.by_agent, s.at, sa.agent_type FROM block_versions s JOIN agents sa ON sa.id = s.by_agent
			WHERE s.block_id = p.block_id AND s.version <= p.version AND s.operation = 'status'
			  AND sa.agent_type = 'human' AND s.status = v.status
			ORDER BY s.version DESC LIMIT 1
		) c ON TRUE
		ORDER BY p.ord
	`, ords, deckIDs, rounds, blockIDs, versions)
	if err != nil {
		return fmt.Errorf("hydrate version read blocks: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			ord                        int
			kind                       *string
			blockThreadID              *int64
			verKeyID                   *string
			blk                        domain.Block
			attID, attThreadID, attSz  *int64
			attName, attType, attKeyID *string
			firstEdit                  *int
			chosenBy                   *int64
			chosenAt                   *time.Time
			chooser                    *string
		)
		if err := rows.Scan(
			&ord, &kind, &blockThreadID, &blk.Content, &blk.Caption, &verKeyID, &attID,
			&attThreadID, &attName, &attType, &attSz, &attKeyID,
			&blk.Status, &firstEdit, &chosenBy, &chosenAt, &chooser,
		); err != nil {
			return fmt.Errorf("scan version read block: %w", err)
		}
		if kind == nil {
			continue
		}
		item := placed[ord]
		if blockThreadID != nil {
			if blk.Content, err = r.crypto.openOptText("block_versions", "content", *blockThreadID, verKeyID, blk.Content); err != nil {
				return fmt.Errorf("decrypt block %d version %d content: %w", item.blockID, item.version, err)
			}
			if blk.Caption, err = r.crypto.openOptText("block_versions", "caption", *blockThreadID, verKeyID, blk.Caption); err != nil {
				return fmt.Errorf("decrypt block %d version %d caption: %w", item.blockID, item.version, err)
			}
		}
		deck := out[item.deckID]
		blk.ID, blk.DeckID, blk.Type, blk.PanelID, blk.AttachmentID = item.blockID, item.deckID, *kind, item.panelID, attID
		blk.Choices = domain.BlockChoices(blk.Type, blk.Content, item.choices, deck.Nature, deck.Choices)
		blk.RecordedAt = item.recorded
		if firstEdit != nil {
			blk.FirstEdit = *firstEdit
		}
		if chosenBy != nil {
			blk.UpdatedBy = *chosenBy
		}
		if chosenAt != nil {
			blk.UpdatedAt = *chosenAt
		}
		if chooser != nil {
			blk.UpdatedByActor.AgentType = *chooser
		}
		columns := blockNullableColumns{attThreadID: attThreadID, attName: attName, attCT: attType, attSize: attSz, attKeyID: attKeyID}
		if attName != nil {
			columns.attID = attID
		}
		hydrateBlockAttachment(&blk, columns)
		deck.Blocks = append(deck.Blocks, blk)
		out[item.deckID] = deck
	}
	return rows.Err()
}

func (r *ContentRepo) ListDeckSends(ctx context.Context, deckIDs []int64) (map[int64][]domain.DeckSend, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		WITH attached AS MATERIALIZED (
		  SELECT deck_id, thread_id FROM deck_threads WHERE deck_id = ANY($1::bigint[])
		), sent AS MATERIALIZED (
		  SELECT m.id, m.thread_id, m.event_data->>'document_id' AS document,
		         COALESCE((m.event_data->>'round')::int, 0) AS round, m.created_at
		  FROM messages m
		  WHERE m.thread_id IN (SELECT thread_id FROM attached) AND m.event = 'document'
		    AND COALESCE((m.event_data->>'deck')::boolean, false)
		    AND (COALESCE((m.event_data->>'feedback')::boolean, false)
		      OR COALESCE((m.event_data->>'done')::boolean, false))
		)
		SELECT a.deck_id, s.round, s.created_at
		FROM sent s JOIN attached a ON a.thread_id = s.thread_id AND a.deck_id::text = s.document
		ORDER BY s.id
	`, deckIDs)
	if err != nil {
		return nil, fmt.Errorf("list deck sends: %w", err)
	}
	defer rows.Close()
	out := make(map[int64][]domain.DeckSend, len(deckIDs))
	for rows.Next() {
		var id int64
		var sent domain.DeckSend
		if err := rows.Scan(&id, &sent.Round, &sent.At); err != nil {
			return nil, fmt.Errorf("scan deck send: %w", err)
		}
		out[id] = append(out[id], sent)
	}
	return out, rows.Err()
}
