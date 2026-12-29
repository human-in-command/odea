package content

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

// DecodeBlockChoicesFunc decodes and validates the choices a call gives to a block
// of the given type in a deck of the given audience.
type DecodeBlockChoicesFunc func(raw []json.RawMessage, blockType, audience string) ([]domain.DeckChoice, error)

// EditBlockInput carries one edit of a block. Nil fields are left unchanged.
type EditBlockInput struct {
	ThreadID   int64
	BlockID    int64
	AgentID    int64
	SessionID  *int64
	Version    int
	Content    *string
	Caption    *string
	Attachment *int64
	Choices    *[]json.RawMessage // an empty array removes them
	Beside     *bool
	// RecommendedSet: the call gives a recommended choice (Recommended nil: remove it).
	RecommendedSet bool
	Recommended    *int
	DecodeChoices  DecodeBlockChoicesFunc
	Keep           bool
	OnOtherWriter  func(panel domain.Block)
}

func (in EditBlockInput) onlyPlaces() bool {
	return in.Content == nil && in.Caption == nil && in.Attachment == nil && in.Choices == nil && !in.RecommendedSet
}

type blockFields struct {
	content      *string
	caption      *string
	attachmentID *int64
}

// EditBlock applies one block edit in a transaction, then refreshes the nature
// of its deck.
func (s *Service) EditBlock(ctx context.Context, actor domain.Actor, in EditBlockInput) error {
	now := s.clock.Now().UTC()
	byReader := actor.Kind == domain.ActorOperator
	var deckID int64
	var changed bool
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		lock, lockErr := s.stores.BlockEditReads.LockBlockDeckForEdit(txCtx, in.ThreadID, in.BlockID)
		var err error
		deckID, err = s.lockedBlockDeckEditable(txCtx, actor, in.ThreadID, lock, lockErr, blockNotFound())
		if err != nil {
			return err
		}
		row, err := s.stores.BlockEditReads.LoadBlockEditRow(txCtx, in.BlockID)
		if err != nil {
			return mapBlockNotFound(err)
		}
		if err := checkBlockEditable(row, in); err != nil {
			return err
		}
		if row.PanelID != nil {
			if ref := domain.CheckPanelContent(row.BlockType, in.Choices != nil, in.Beside != nil, false); ref != nil {
				return ref
			}
		}
		if in.Beside != nil {
			if err := s.openRoundForAuthor(txCtx, actor, deckID); err != nil {
				return err
			}
			if err := s.placeBlock(txCtx, actor, in.ThreadID, deckID, in.BlockID, row.BlockType, *in.Beside); err != nil {
				return err
			}
		}
		if in.onlyPlaces() {
			// Only its place changes: neither its version, nor the verdict it received.
			return nil
		}
		changed = true
		fields, err := s.editedBlockFields(txCtx, row, in)
		if err != nil {
			return err
		}
		choices, err := editedBlockChoices(&row, in)
		if err != nil {
			return err
		}
		if err := editedBlockRecommended(&row, in, choices); err != nil {
			return err
		}
		if byReader {
			if _, now, err = s.lockDeckThenClock(txCtx, deckID); err != nil {
				return err
			}
		}
		if err := s.writeBlockEdit(txCtx, blockEditWrite{
			actor: actor, row: row, deckID: deckID, fields: fields, choices: choices, in: in, now: now,
		}); err != nil {
			return err
		}
		return s.settlePanelWrite(txCtx, panelWrite{
			blockID: in.BlockID, sessionID: in.SessionID, keep: in.Keep, onOtherWriter: in.OnOtherWriter,
		})
	})
	if err != nil || !changed {
		return err
	}
	return s.RefreshDeckNature(ctx, deckID)
}

// checkBlockEditable refuses archived decks and blocks, and a stale version.
func checkBlockEditable(row contentports.BlockEditRow, in EditBlockInput) error {
	if row.DeckArchived != nil {
		return domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
	}
	if row.Archived != nil {
		return domain.Conflict(apiv3.CodeDocumentArchived, "This block is archived.", "Restore the block before editing it.")
	}
	if in.Version <= 0 {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Field 'version' is required to edit a block.",
			"Provide the current block version to prevent conflicting edits.",
			apiv3.FieldProblem{Name: "version", Problem: "must be a positive integer"},
		)
	}
	if in.Version != row.Version {
		currentBy := row.UpdatedBy
		if row.UpdatedBy != "" && row.UpdatedOn != "" {
			currentBy = row.UpdatedBy + "@" + row.UpdatedOn
		}
		return domain.StaleBlockVersion(row.Version, currentBy, row.UpdatedAt)
	}
	return nil
}

// editedBlockFields validates the attachment, content and caption of an edit
// and returns the values the block takes.
func (s *Service) editedBlockFields(ctx context.Context, row contentports.BlockEditRow, in EditBlockInput) (blockFields, error) {
	f := blockFields{content: row.Content, caption: row.Caption, attachmentID: row.AttachmentID}
	if in.Attachment != nil {
		if err := s.checkBlockAttachment(ctx, row.BlockType, *in.Attachment, in.ThreadID); err != nil {
			return f, err
		}
		attID := *in.Attachment
		f.attachmentID = &attID
	}
	if in.Content != nil {
		c, err := validBlockContent(row.BlockType, *in.Content)
		if err != nil {
			return f, err
		}
		f.content = &c
	}
	if in.Caption != nil {
		caption, err := validBlockCaption(row.BlockType, *in.Caption)
		if err != nil {
			return f, err
		}
		f.caption = caption
	}
	return f, nil
}

func (s *Service) checkBlockAttachment(ctx context.Context, blockType string, attachmentID, threadID int64) error {
	if domain.BlockType(blockType) == domain.BlockTypeText {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Text blocks do not have an attachment; edit 'content' instead.",
			"Provide 'content' for text blocks.",
			apiv3.FieldProblem{Name: "attachment", Problem: "not supported on text blocks"},
		)
	}
	if attachmentID <= 0 {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Attachment ID must be a positive integer.",
			"Provide a valid attachment identifier.",
			apiv3.FieldProblem{Name: "attachment", Problem: "must be a positive integer"},
		)
	}
	exists, err := s.stores.BlockEditReads.BlockAttachmentVisible(ctx, attachmentID, threadID)
	if err != nil {
		return err
	}
	if !exists {
		return domain.NotFound(
			apiv3.CodeAttachmentMissing,
			"Attachment not found in this thread.",
			"Verify the attachment ID.",
		)
	}
	return nil
}

func validBlockContent(blockType, content string) (string, error) {
	if domain.BlockType(blockType) == domain.BlockTypeAttachment {
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Attachment blocks do not have text content; edit 'caption' instead.",
			"Provide 'caption' for attachment blocks.",
		)
	}
	var (
		c   string
		ref *domain.Refusal
	)
	if domain.BlockType(blockType) == domain.BlockTypeSection {
		c, ref = domain.ValidateSectionContent(content)
	} else {
		c, ref = domain.ValidateDocumentContent(content)
	}
	if ref != nil {
		return "", ref
	}
	return c, nil
}

// validBlockCaption returns the trimmed caption, nil when it is empty.
func validBlockCaption(blockType, caption string) (*string, error) {
	if domain.BlockType(blockType) == domain.BlockTypeText {
		return nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Text blocks do not have a caption; edit 'content' instead.",
			"Provide 'content' for text blocks.",
		)
	}
	capPtr, ref := domain.ValidateBlockCaption(caption)
	if ref != nil {
		return nil, ref
	}
	return capPtr, nil
}

// editedBlockChoices returns the choices after the edit, and stores the new
// encoded choices on the row when the call replaces them.
func editedBlockChoices(row *contentports.BlockEditRow, in EditBlockInput) ([]domain.DeckChoice, error) {
	choices := domain.BlockChoices(row.BlockType, row.Content, row.ChoicesRaw, row.DeckNature, domain.ParseDeckChoices(row.DeckChoiceRaw))
	if in.Choices == nil {
		return choices, nil
	}
	choices, err := in.DecodeChoices(*in.Choices, row.BlockType, row.DeckAudience)
	if err != nil {
		return nil, err
	}
	if row.ChoicesRaw, err = domain.EncodeBlockChoices(choices); err != nil {
		return nil, fmt.Errorf("encode block choices: %w", err)
	}
	return choices, nil
}

type blockEditWrite struct {
	actor   domain.Actor
	row     contentports.BlockEditRow
	deckID  int64
	fields  blockFields
	choices []domain.DeckChoice
	in      EditBlockInput
	now     time.Time
}

// nextBlockStatus is the verdict a block holds after an edit: a changed
// question, a reviewed or delivered deck or a resumed choice asks it again.
func nextBlockStatus(row contentports.BlockEditRow, choices []domain.DeckChoice, replacesChoices bool) *string {
	status := row.Status
	if replacesChoices {
		// other choices ask another question: the former verdict stays in block_versions
		status = domain.UndecidedBlockStatus(choices)
	}
	deckState := domain.DeckState(row.DeckState)
	switch {
	case deckState == domain.DeckStateReviewed:
		return domain.UndecidedBlockStatus(choices)
	case answerIsOfAnEarlierWording(row) && domain.IsBlockDecided(row.Status):
		// In-place versioning: keep the old verdict in block_versions at the
		// current version and reset the block status to to_review so the
		// reviewer sees the updated version with its previous verdict and diff.
		return domain.UndecidedBlockStatus(choices)
	case row.Status != nil && domain.ChoiceResumes(*row.Status, choices):
		return domain.UndecidedBlockStatus(choices)
	}
	return status
}

func answerIsOfAnEarlierWording(row contentports.BlockEditRow) bool {
	state := domain.DeckState(row.DeckState)
	return state == domain.DeckStateReady || (state == domain.DeckStateDraft && row.DeckRound > 1)
}

func (s *Service) writeBlockEdit(ctx context.Context, w blockEditWrite) error {
	byReader := w.actor.Kind == domain.ActorOperator
	round, err := s.editedRound(ctx, w.actor, w.deckID)
	if err != nil {
		return err
	}
	status := nextBlockStatus(w.row, w.choices, w.in.Choices != nil)
	if byReader && w.in.Choices == nil {
		status = w.row.Status
	}
	update := contentports.BlockEditUpdate{
		BlockID: w.in.BlockID, Content: w.fields.content, AttachmentID: w.fields.attachmentID, Caption: w.fields.caption,
		Version: w.row.Version + 1, Status: status,
		AgentID: w.in.AgentID, SessionID: w.in.SessionID, At: w.now, ChoicesRaw: w.row.ChoicesRaw,
		Recommended: w.row.Recommended,
	}
	if err := s.stores.BlockEditWrites.UpdateBlockEdit(ctx, update); err != nil {
		return err
	}
	if err := s.stores.BlockEditWrites.InsertBlockEditVersion(ctx, update, round, w.row.Position, w.row.Archived != nil); err != nil {
		return err
	}
	if byReader {
		return nil
	}
	// an edited content asks the decision of its panel again, as an edited panel does
	delivered := domain.DeckState(w.row.DeckState) == domain.DeckStateReviewed || answerIsOfAnEarlierWording(w.row)
	return s.askPanelAgain(ctx, w.in.BlockID, w.in.AgentID, w.in.SessionID, w.now,
		func(status string, choices []domain.DeckChoice) bool { return delivered || sentBack(status, choices) })
}

func (s *Service) editedRound(ctx context.Context, actor domain.Actor, deckID int64) (int, error) {
	if actor.Kind != domain.ActorOperator {
		return s.openNextVersion(ctx, actor, deckID)
	}
	v, err := s.stores.DeckLifecycle.LockDeckVersion(ctx, deckID)
	return max(v.Round, 1), err
}

// placeBlock puts a block beside the panel before it, or below it.
func (s *Service) placeBlock(ctx context.Context, actor domain.Actor, threadID, deckID, blockID int64, blockType string, beside bool) error {
	if beside {
		if ref := domain.CheckBesideType(blockType); ref != nil {
			return ref
		}
		deck, err := s.GetDeck(ctx, actor, threadID, deckID, false)
		if err != nil {
			return err
		}
		if ref := domain.CheckBeside(domain.BlocksBefore(deck.Blocks, blockID)); ref != nil {
			return ref
		}
	}
	return s.stores.BlockEditWrites.SetBlockBeside(ctx, blockID, beside)
}

// editedBlockRecommended stores on the row the recommended choice after the edit. A call
// that gives one sets it; replacing the choices without giving one removes it, since the
// position it named no longer means the same choice.
func editedBlockRecommended(row *contentports.BlockEditRow, in EditBlockInput, choices []domain.DeckChoice) error {
	switch {
	case in.RecommendedSet:
		row.Recommended = in.Recommended
	case in.Choices != nil:
		row.Recommended = nil
	}
	if ref := domain.ValidateRecommended(row.Recommended, choices); ref != nil {
		return ref
	}
	return nil
}
