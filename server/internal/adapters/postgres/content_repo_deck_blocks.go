package postgres

// ContentRepo deck block internals: deck listing, block and remark listing, and the
// block choice column resolution used by deck reads.

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// blockNullableColumns holds the nullable columns shared by the single- and
// multi-row block reads; their order matches the block SELECT column lists.
type blockNullableColumns struct {
	sessionCode, sessionRole                                              *string
	ownerName, ownerMachine, ownerType, ownerRepo                         *string
	updName, updMachine, updType, updRepo, updSessionCode, updSessionRole *string
	attID                                                                 *int64
	attThreadID                                                           *int64
	attName, attCT, attKeyID                                              *string
	attSize                                                               *int64
	claim                                                                 panelClaimColumns
}

// scanTargets returns the scan destinations of the nullable columns, in order.
func (c *blockNullableColumns) scanTargets() []any {
	return []any{
		&c.sessionCode, &c.sessionRole,
		&c.ownerName, &c.ownerMachine, &c.ownerType, &c.ownerRepo,
		&c.updName, &c.updMachine, &c.updType, &c.updRepo, &c.updSessionCode, &c.updSessionRole,
		&c.attID, &c.attThreadID, &c.attName, &c.attCT, &c.attSize, &c.attKeyID,
		&c.claim.sessionID, &c.claim.since, &c.claim.announcedAt, &c.claim.endedAt,
		&c.claim.name, &c.claim.machine, &c.claim.agentType, &c.claim.repo, &c.claim.code, &c.claim.role, &c.claim.agentID,
	}
}

// blockRowScanner is satisfied by pgx.Row and pgx.Rows.
type blockRowScanner interface {
	Scan(dest ...any) error
}

// blockFixedScanTargets lists the scan destinations before the nullable columns.
func blockFixedScanTargets(b *domain.Block) []any {
	return []any{
		&b.ID, &b.DeckID, &b.ThreadID, &b.Position, &b.Round, &b.Type,
		&b.Content, &b.AttachmentID, &b.Caption, &b.Status, &b.Version,
		&b.CreatedBy, &b.CreatedSession, &b.OwnerAgent, &b.UpdatedBy, &b.UpdatedSession,
		&b.CreatedAt, &b.UpdatedAt, &b.ArchivedAt, &b.ArchivedBy,
		&b.Author.Name, &b.Author.Machine, &b.Author.AgentType, &b.Author.Repo,
	}
}

// scanBlockRow scans one block row in the fixed column order of the block SELECTs.
func scanBlockRow(row blockRowScanner, b *domain.Block, c *blockNullableColumns, own *blockChoiceColumns) error {
	targets := append(append([]any{}, blockFixedScanTargets(b)...), c.scanTargets()...)
	targets = append(targets, &b.PanelID, &b.HasContents, &b.Beside, &b.Recommended,
		&own.choices, &own.blockKeyID, &own.deckNature, &own.deckChoices, &own.deckThreadID, &own.deckKeyID)
	return row.Scan(targets...)
}

func (r *ContentRepo) decryptScannedBlock(b *domain.Block, own *blockChoiceColumns) error {
	var err error
	if b.Content, err = r.crypto.openOptText("blocks", "content", b.ThreadID, own.blockKeyID, b.Content); err != nil {
		return err
	}
	if b.Caption, err = r.crypto.openOptText("blocks", "caption", b.ThreadID, own.blockKeyID, b.Caption); err != nil {
		return err
	}
	if own.choices, err = r.crypto.openOptJSON("blocks", "choices", b.ThreadID, own.blockKeyID, own.choices); err != nil {
		return err
	}
	if own.deckChoices, err = r.crypto.openOptJSON("decks", "choice", own.deckThreadID, own.deckKeyID, own.deckChoices); err != nil {
		return err
	}
	return nil
}

// hydrateBlockActors fills a scanned block's author, owner, updater and attachment
// fields from the nullable row columns.
func hydrateBlockActors(b *domain.Block, c blockNullableColumns) {
	b.Author.AgentID = b.CreatedBy
	b.Author.SessionID = b.CreatedSession
	if c.sessionCode != nil {
		b.Author.SessionCode = *c.sessionCode
	}
	if c.sessionRole != nil {
		b.Author.SessionRole = *c.sessionRole
	}
	b.Owner = domain.ActorIdentity{AgentID: b.OwnerAgent}
	if c.ownerName != nil {
		b.Owner.Name = *c.ownerName
	} else {
		b.Owner = b.Author
	}
	if c.ownerMachine != nil {
		b.Owner.Machine = *c.ownerMachine
	}
	if c.ownerType != nil {
		b.Owner.AgentType = *c.ownerType
	}
	if c.ownerRepo != nil {
		b.Owner.Repo = *c.ownerRepo
	}
	hydrateBlockUpdater(b, c)
	hydrateBlockAttachment(b, c)
	b.Claim = c.claim.claim()
}

// hydrateBlockUpdater fills the block's last updater, falling back to the author.
func hydrateBlockUpdater(b *domain.Block, c blockNullableColumns) {
	b.UpdatedByActor = domain.ActorIdentity{AgentID: b.UpdatedBy, SessionID: b.UpdatedSession}
	if c.updName != nil {
		b.UpdatedByActor.Name = *c.updName
	} else {
		b.UpdatedByActor = b.Author
	}
	if c.updMachine != nil {
		b.UpdatedByActor.Machine = *c.updMachine
	}
	if c.updType != nil {
		b.UpdatedByActor.AgentType = *c.updType
	}
	if c.updRepo != nil {
		b.UpdatedByActor.Repo = *c.updRepo
	}
	if c.updSessionCode != nil {
		b.UpdatedByActor.SessionCode = *c.updSessionCode
	}
	if c.updSessionRole != nil {
		b.UpdatedByActor.SessionRole = *c.updSessionRole
	}
}

// hydrateBlockAttachment rebuilds the block's attachment, marking a vanished row deleted.
func hydrateBlockAttachment(b *domain.Block, c blockNullableColumns) {
	if b.AttachmentID == nil {
		return
	}
	if c.attID == nil {
		b.Attachment = &domain.BlockAttachment{
			ID:          *b.AttachmentID,
			ContentType: "application/octet-stream",
			Deleted:     true,
		}
		return
	}
	att := &domain.BlockAttachment{
		ID:           *c.attID,
		ContentKeyID: c.attKeyID,
		Deleted:      false,
	}
	if c.attThreadID != nil {
		att.ThreadID = *c.attThreadID
	}
	if c.attName != nil {
		att.Name = *c.attName
	}
	if c.attCT != nil {
		att.ContentType = *c.attCT
	}
	if c.attSize != nil {
		att.SizeBytes = *c.attSize
	}
	b.Attachment = att
}

func (r *ContentRepo) listDeckBlocks(ctx context.Context, threadID, deckID int64, includeArchived bool) ([]domain.Block, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT
			b.id, b.deck_id, b.thread_id, b.position, b.round, b.type,
			b.content, b.attachment_id, b.caption, b.status, b.version,
			b.created_by, b.created_session, b.owner_agent, b.updated_by, b.updated_session,
			b.created_at, b.updated_at, b.archived_at, b.archived_by,
			a.name, m.name, a.agent_type, a.repo,
			s.code, s.role,
			oa.name, om.name, oa.agent_type, oa.repo,
			ua.name, um.name, ua.agent_type, ua.repo,
			us.code, us.role,
			att.id, att.thread_id, att.name, att.content_type, att.size_bytes, att.content_key_id,
			b.writer_session, b.writing_since, b.announced_at, ws.ended_at,
			wa.name, wm.name, wa.agent_type, wa.repo, ws.code, ws.role, ws.agent_id,
			b.panel_id, EXISTS (SELECT 1 FROM blocks c WHERE c.panel_id = b.id AND c.archived_at IS NULL),
			b.beside, b.recommended, b.choices, b.content_key_id, dk.nature, dk.choice, dk.thread_id, dk.content_key_id
		FROM blocks b
		JOIN decks dk ON dk.id = b.deck_id
		JOIN agents a ON a.id = b.created_by
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = b.created_session
		LEFT JOIN agents oa ON oa.id = b.owner_agent
		LEFT JOIN machines om ON om.id = oa.machine_id
		LEFT JOIN agents ua ON ua.id = b.updated_by
		LEFT JOIN machines um ON um.id = ua.machine_id
		LEFT JOIN sessions us ON us.id = b.updated_session
		LEFT JOIN attachments att ON att.id = b.attachment_id
		LEFT JOIN sessions ws ON ws.id = b.writer_session
		LEFT JOIN agents wa ON wa.id = ws.agent_id
		LEFT JOIN machines wm ON wm.id = wa.machine_id
		WHERE b.deck_id = $1
		  AND ($2::boolean OR b.archived_at IS NULL)
		ORDER BY b.position ASC, b.id ASC
	`, deckID, includeArchived)
	if err != nil {
		return nil, fmt.Errorf("list blocks for deck %d: %w", deckID, err)
	}
	defer rows.Close()

	var (
		out              []domain.Block
		currentSectionID *int64
	)
	for rows.Next() {
		var (
			b   domain.Block
			c   blockNullableColumns
			own blockChoiceColumns
		)
		if err := scanBlockRow(rows, &b, &c, &own); err != nil {
			return nil, fmt.Errorf("scan block: %w", err)
		}
		if err := r.decryptScannedBlock(&b, &own); err != nil {
			return nil, fmt.Errorf("decrypt block %d: %w", b.ID, err)
		}
		b.Choices = own.resolve(b)
		hydrateBlockActors(&b, c)
		if b.Type == "section" {
			if b.ArchivedAt == nil {
				secID := b.ID
				currentSectionID = &secID
			}
		} else if currentSectionID != nil {
			secID := *currentSectionID
			b.SectionID = &secID
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := r.hydrateBlockExtras(ctx, threadID, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *ContentRepo) listDeckGlobalRemarks(ctx context.Context, deckID int64) ([]domain.BlockRemark, error) {
	return r.listRemarksByFilter(ctx, `WHERE br.deck_id = $1 AND br.block_id IS NULL`, deckID, "global")
}

func (r *ContentRepo) listBlockRemarks(ctx context.Context, blockID int64) ([]domain.BlockRemark, error) {
	return r.listRemarksByFilter(ctx, `WHERE br.block_id = $1`, blockID, "block")
}

func (r *ContentRepo) listRemarksByFilter(ctx context.Context, whereClause string, arg int64, label string) ([]domain.BlockRemark, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT
			br.id, br.block_id, br.deck_id, br.thread_id, br.round, br.reply_to, br.body,
			br.by_agent, br.by_session, br.at, br.anchor, br.anchor_version, br.content_key_id,
			br.resolved_at, br.resolved_by,
			a.name, m.name, a.agent_type, a.repo,
			s.code, s.role
		FROM block_remarks br
		JOIN agents a ON a.id = br.by_agent
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = br.by_session
		`+whereClause+`
		ORDER BY br.id ASC
	`, arg)
	if err != nil {
		return nil, fmt.Errorf("list %s remarks for %d: %w", label, arg, err)
	}
	defer rows.Close()

	var out []domain.BlockRemark
	for rows.Next() {
		var (
			rm          domain.BlockRemark
			keyID       *string
			resolvedBy  *string
			sessionCode *string
			sessionRole *string
		)
		if err := rows.Scan(
			&rm.ID, &rm.BlockID, &rm.DeckID, &rm.ThreadID, &rm.Round, &rm.ReplyTo, &rm.Body,
			&rm.ByAgent, &rm.BySession, &rm.At, &rm.Anchor, &rm.AnchorVersion, &keyID,
			&rm.ResolvedAt, &resolvedBy,
			&rm.Author.Name, &rm.Author.Machine, &rm.Author.AgentType, &rm.Author.Repo,
			&sessionCode, &sessionRole,
		); err != nil {
			return nil, fmt.Errorf("scan %s remark: %w", label, err)
		}
		if rm.Body, err = r.crypto.openText("block_remarks", "body", rm.ThreadID, keyID, rm.Body); err != nil {
			return nil, fmt.Errorf("decrypt remark %d body: %w", rm.ID, err)
		}
		if rm.Anchor, err = r.crypto.openOptJSON("block_remarks", "anchor", rm.ThreadID, keyID, rm.Anchor); err != nil {
			return nil, fmt.Errorf("decrypt remark %d anchor: %w", rm.ID, err)
		}
		rm.Author.AgentID = rm.ByAgent
		rm.Author.SessionID = rm.BySession
		if sessionCode != nil {
			rm.Author.SessionCode = *sessionCode
		}
		if sessionRole != nil {
			rm.Author.SessionRole = *sessionRole
		}
		if resolvedBy != nil {
			rm.ResolvedBy = *resolvedBy
		}
		out = append(out, rm)
	}
	return out, rows.Err()
}

// blockChoiceColumns carries the columns domain.BlockChoices needs: the block's own
// choices, and the deck's, which still rule the blocks that predate per-panel choices.
type blockChoiceColumns struct {
	choices      []byte
	blockKeyID   *string
	deckNature   string
	deckChoices  []byte
	deckThreadID int64
	deckKeyID    *string
}

// hydrateBlockExtras loads each block's remarks and open proposals in place.
func (r *ContentRepo) hydrateBlockExtras(ctx context.Context, threadID int64, blocks []domain.Block) error {
	for i := range blocks {
		remarks, err := r.listBlockRemarks(ctx, blocks[i].ID)
		if err != nil {
			return err
		}
		blocks[i].Remarks = remarks
		proposals, err := r.ListBlockProposals(ctx, threadID, blocks[i].ID)
		if err != nil {
			return err
		}
		var openProps []domain.BlockProposal
		for _, p := range proposals {
			if p.State == "open" {
				openProps = append(openProps, p)
			}
		}
		blocks[i].OpenProposals = openProps
	}
	return nil
}

func (c blockChoiceColumns) resolve(b domain.Block) []domain.DeckChoice {
	return domain.BlockChoices(b.Type, b.Content, c.choices, c.deckNature, domain.ParseDeckChoices(c.deckChoices))
}

// RefreshDeckNature sets a deck to decide when a live block offers choices of its own,
// keeps it so while it holds blocks that predate per-panel choices, and to read
// otherwise. The older blocks of a deck to read keep asking nothing when it turns to
// decide: that is written on them first.
func (r *ContentRepo) RefreshDeckNature(ctx context.Context, deckID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	var deckNature string
	err := q.QueryRow(ctx, `SELECT nature FROM decks WHERE id = $1`, deckID).Scan(&deckNature)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load nature of deck %d: %w", deckID, err)
	}
	if deckNature == "read" {
		if err := r.settleOlderReadBlocks(ctx, q, deckID); err != nil {
			return err
		}
	}
	rows, err := q.Query(ctx, `
		SELECT id, thread_id, type, choices, content_key_id, archived_at IS NOT NULL
		FROM blocks
		WHERE deck_id = $1
	`, deckID)
	if err != nil {
		return fmt.Errorf("load blocks for nature of deck %d: %w", deckID, err)
	}
	defer rows.Close()

	hasLiveChoices := false
	hasLegacyUndecided := false
	for rows.Next() {
		var (
			blockID  int64
			threadID int64
			bType    string
			choices  []byte
			keyID    *string
			archived bool
		)
		if err := rows.Scan(&blockID, &threadID, &bType, &choices, &keyID, &archived); err != nil {
			return fmt.Errorf("scan block for nature of deck %d: %w", deckID, err)
		}
		if choices == nil {
			if bType != "section" {
				hasLegacyUndecided = true
			}
			continue
		}
		if archived {
			continue
		}
		plainChoices, err := r.crypto.openOptJSON("blocks", "choices", threadID, keyID, choices)
		if err != nil {
			return fmt.Errorf("decrypt block %d choices for deck %d nature: %w", blockID, deckID, err)
		}
		if len(domain.ParseDeckChoices(plainChoices)) > 0 {
			hasLiveChoices = true
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate blocks for nature of deck %d: %w", deckID, err)
	}
	nextNature := "read"
	if hasLiveChoices || (deckNature == "decide" && hasLegacyUndecided) {
		nextNature = "decide"
	}
	if _, err := q.Exec(ctx, `UPDATE decks SET nature = $2 WHERE id = $1`, deckID, nextNature); err != nil {
		return fmt.Errorf("refresh nature of deck %d: %w", deckID, err)
	}
	return nil
}

func (r *ContentRepo) GetRemarkScope(ctx context.Context, remarkID int64) (int64, int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var deckID, threadID int64
	err := q.QueryRow(ctx, `SELECT deck_id, thread_id FROM block_remarks WHERE id = $1`, remarkID).Scan(&deckID, &threadID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, domain.ErrNotFound
		}
		return 0, 0, fmt.Errorf("get remark %d scope: %w", remarkID, err)
	}
	return deckID, threadID, nil
}

func (r *ContentRepo) ListDecks(ctx context.Context, threadID int64, includeArchived bool, limit int) ([]domain.Deck, error) {
	q := QuerierFromContext(ctx, r.pool)
	if limit <= 0 {
		limit = apiv3.PageLimitDefault
	}
	rows, err := q.Query(ctx, `
		SELECT
			dk.id, dk.thread_id, ot.subject, ot.content_key_id, dt.is_origin, dt.access_mode,
			dk.title, dk.owner_agent, dk.created_session,
			dk.created_at, dk.archived_at, dk.archived_by,
			dk.nature, dk.choice, dk.audience,
			dt.pinned_at,
			dt.pinned_by,
			dk.state, dk.round, dk.ready_at, dk.ready_by, dk.ready_session, dk.reviewed_at, dk.question, dk.content_key_id,
			ld.id AS legacy_document_id,
			a.name, m.name, a.agent_type, a.repo,
			s.code, s.role
		FROM deck_threads dt
		JOIN decks dk ON dk.id = dt.deck_id
		JOIN threads ot ON ot.id = dk.thread_id
		LEFT JOIN LATERAL (
			SELECT d.id
			FROM documents d
			WHERE d.thread_id = dk.thread_id AND d.deck_id = dk.id
			ORDER BY d.id ASC
			LIMIT 1
		) ld ON true
		JOIN agents a ON a.id = dk.owner_agent
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = dk.created_session
		WHERE dt.thread_id = $1
		  AND ($2::boolean OR dk.archived_at IS NULL)
		ORDER BY dk.id ASC
		LIMIT $3
	`, threadID, includeArchived, limit)
	if err != nil {
		return nil, fmt.Errorf("list decks in thread %d: %w", threadID, err)
	}
	defer rows.Close()

	var out []domain.Deck
	var deckIDs []int64
	for rows.Next() {
		dk, err := r.scanDeckListRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, dk)
		deckIDs = append(deckIDs, dk.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(deckIDs) > 0 {
		byDeck, err := r.listDeckThreadsBulk(ctx, deckIDs)
		if err != nil {
			return nil, err
		}
		for i := range out {
			out[i].AttachedThreads = byDeck[out[i].ID]
		}
	}
	return out, nil
}

func (r *ContentRepo) scanDeckListRow(rows pgx.Rows) (domain.Deck, error) {
	var (
		dk          domain.Deck
		originKeyID *string
		choiceJSON  []byte
		deckKeyID   *string
		archivedBy  *string
		pinnedBy    *string
		sessionCode *string
		sessionRole *string
	)
	if err := rows.Scan(
		&dk.ID, &dk.ThreadID, &dk.OriginThreadSubject, &originKeyID, &dk.IsOrigin, &dk.AccessMode,
		&dk.Title, &dk.OwnerAgent, &dk.CreatedSession,
		&dk.CreatedAt, &dk.ArchivedAt, &archivedBy,
		&dk.Nature, &choiceJSON, &dk.Audience, &dk.PinnedAt, &pinnedBy,
		&dk.State, &dk.Round, &dk.ReadyAt, &dk.ReadyBy, &dk.ReadySession, &dk.ReviewedAt, &dk.Question, &deckKeyID,
		&dk.LegacyDocumentID,
		&dk.Owner.Name, &dk.Owner.Machine, &dk.Owner.AgentType, &dk.Owner.Repo,
		&sessionCode, &sessionRole,
	); err != nil {
		return domain.Deck{}, fmt.Errorf("scan deck: %w", err)
	}
	var err error
	if dk.OriginThreadSubject, err = r.crypto.readThreadText(dk.ThreadID, "subject", originKeyID, dk.OriginThreadSubject); err != nil {
		return domain.Deck{}, fmt.Errorf("open origin thread %d subject: %w", dk.ThreadID, err)
	}
	if dk.Title, err = r.crypto.openText("decks", "title", dk.ThreadID, deckKeyID, dk.Title); err != nil {
		return domain.Deck{}, fmt.Errorf("decrypt deck %d title: %w", dk.ID, err)
	}
	if dk.Question, err = r.crypto.openOptText("decks", "question", dk.ThreadID, deckKeyID, dk.Question); err != nil {
		return domain.Deck{}, fmt.Errorf("decrypt deck %d question: %w", dk.ID, err)
	}
	if choiceJSON, err = r.crypto.openOptJSON("decks", "choice", dk.ThreadID, deckKeyID, choiceJSON); err != nil {
		return domain.Deck{}, fmt.Errorf("decrypt deck %d choice: %w", dk.ID, err)
	}
	completeDeckRow(&dk, sessionCode, sessionRole, archivedBy, pinnedBy, choiceJSON)
	return dk, nil
}

// SetDeckQuestion writes what the deck asks; nil removes it.
func (r *ContentRepo) SetDeckQuestion(ctx context.Context, deckID int64, question *string) error {
	q := QuerierFromContext(ctx, r.pool)
	if err := r.crypto.updateDeckPreservingRow(ctx, q, deckID, nil, true, question); err != nil {
		return fmt.Errorf("set deck %d question: %w", deckID, err)
	}
	return nil
}
