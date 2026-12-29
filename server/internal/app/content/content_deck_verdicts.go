package content

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

type BlockVerdictInput struct {
	BlockID int64
	Status  *string
	Version int
	Round   *int
}

type SetBlockStatusInput struct {
	Status  *string
	Version int
	Round   *int
}

// SetBlockStatus records a human operator verdict on a review deck block.
// Agents are strictly refused with 403 Forbidden.
func (s *Service) SetBlockStatus(ctx context.Context, actor domain.Actor, threadID, blockID int64, in SetBlockStatusInput) (domain.Block, []string, error) {
	reviewing, err := s.isHumanReviewingHumanDeck(ctx, actor, threadID, blockID)
	if err != nil {
		return domain.Block{}, nil, err
	}
	if err := s.requireVerdictThread(ctx, actor, threadID); err != nil {
		return domain.Block{}, nil, err
	}

	statusPtr := normalizeBlockStatusInput(in.Status)

	now := s.clock.Now().UTC()
	var updated domain.Block
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		humanAgentID, err := s.stores.ThreadAgents.EnsureHumanAgent(txCtx, actor.UserID, actor.UserLogin, now)
		if err != nil {
			return err
		}
		blk, err := s.stores.Blocks.GetBlock(txCtx, threadID, blockID)
		if err != nil {
			return mapBlockNotFound(err)
		}
		block, err := s.writeDeckVerdict(txCtx, threadID, blk.DeckID, BlockVerdictInput{BlockID: blockID, Status: statusPtr, Version: in.Version, Round: in.Round}, humanAgentID)
		if err != nil {
			return err
		}
		updated = block
		return nil
	})
	if err != nil {
		return domain.Block{}, nil, err
	}
	if err := s.decryptBlockAttachment(updated.Attachment); err != nil {
		return domain.Block{}, nil, err
	}
	s.stampPanelProgress(&updated)
	woken := []string{}
	if !reviewing {
		statusLabel := ""
		if updated.Status != nil {
			statusLabel = domain.BlockStatusLabel(*updated.Status, updated.Choices)
		}
		woken = s.warnBlockAuthor(ctx, actor, threadID, blockID, func(who string, bid int64, subject string) string {
			return domain.LineBlockStatus(who, bid, statusLabel, threadID, subject)
		})
	}
	return updated, woken, nil
}

// requireVerdictThread lets only the human operator set verdicts, on an open thread.
func (s *Service) requireVerdictThread(ctx context.Context, actor domain.Actor, threadID int64) error {
	if actor.Kind != domain.ActorOperator {
		return domain.Forbidden(
			apiv3.CodeHumanOnly,
			"Only a human operator can set a verdict on a review deck block.",
			"Use the operator UI endpoint with human operator authentication.",
		)
	}
	thread, err := s.requireThreadReadable(ctx, actor, threadID)
	if err != nil {
		return err
	}
	if thread.State == "closed" {
		return domain.Conflict(apiv3.CodeThreadClosed, "Thread is closed.", "Reopen the thread first.")
	}
	if thread.State == "archived" {
		return domain.Conflict(apiv3.CodeThreadArchived, "Thread is archived.", "Archived threads are read-only.")
	}
	return nil
}

// SetBlockVerdicts records the human's verdicts on several blocks of one deck, all
// or none: any refusal leaves every block as it was. The blocks come back in the
// order given.
func (s *Service) SetBlockVerdicts(ctx context.Context, actor domain.Actor, threadID, deckID int64, in []BlockVerdictInput) ([]domain.Block, error) {
	if err := s.requireVerdictThread(ctx, actor, threadID); err != nil {
		return nil, err
	}
	order, err := verdictOrder(in)
	if err != nil {
		return nil, err
	}

	now := s.clock.Now().UTC()
	updated := make([]domain.Block, len(in))
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		deck, err := s.stores.Decks.GetDeck(txCtx, threadID, deckID, true)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(apiv3.CodeNotFound, "Deck not found.", "Verify the deck ID.")
			}
			return err
		}
		if deck.ArchivedAt != nil {
			return domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
		}
		humanAgentID, err := s.stores.ThreadAgents.EnsureHumanAgent(txCtx, actor.UserID, actor.UserLogin, now)
		if err != nil {
			return err
		}
		for _, i := range order {
			updated[i], err = s.writeDeckVerdict(txCtx, threadID, deck.ID, in[i], humanAgentID)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range updated {
		if err := s.decryptBlockAttachment(updated[i].Attachment); err != nil {
			return nil, err
		}
		s.stampPanelProgress(&updated[i])
	}
	return updated, nil
}

// writeDeckVerdict checks one verdict and writes it on the version it names, within
// the caller's transaction.
func (s *Service) writeDeckVerdict(ctx context.Context, threadID, deckID int64, in BlockVerdictInput, humanAgentID int64) (domain.Block, error) {
	v, now, err := s.lockDeckThenClock(ctx, deckID)
	if err != nil {
		return domain.Block{}, err
	}
	target := domain.ReaderRound(string(v.State), v.Round, in.Round)
	past := target < v.Round
	blk, _, err := s.blockForVerdict(ctx, threadID, in.BlockID, past)
	if err != nil {
		return domain.Block{}, err
	}
	if blk.DeckID != deckID {
		return domain.Block{}, domain.NotFound(apiv3.CodeNotFound, fmt.Sprintf("Block %d is not in this deck.", blk.ID), "Send the blocks of one deck.")
	}
	statusPtr := normalizeBlockStatusInput(in.Status)
	if past {
		return s.writePastVerdict(ctx, threadID, blk, target, statusPtr, in.Version, humanAgentID, now)
	}
	if err := checkBlockVerdictAllowed(blk, statusPtr, in.Version); err != nil {
		return domain.Block{}, err
	}
	return s.stores.Blocks.UpdateBlockStatus(ctx, threadID, blk.ID, statusPtr, in.Version, humanAgentID, nil, now)
}

func (s *Service) writePastVerdict(ctx context.Context, threadID int64, blk domain.Block, round int, status *string, readVersion int, humanAgentID int64, now time.Time) (domain.Block, error) {
	deck, _, err := s.stores.Decks.GetDeckForRound(ctx, threadID, blk.DeckID, true, round)
	if err != nil {
		return domain.Block{}, err
	}
	i := slices.IndexFunc(deck.Blocks, func(b domain.Block) bool { return b.ID == blk.ID })
	if i < 0 {
		return domain.Block{}, blockNotFound()
	}
	seen := deck.Blocks[i]
	if err := checkBlockVerdictAllowed(seen, status, 0); err != nil {
		return domain.Block{}, err
	}
	if readVersion > 0 && !seen.ReadAsRecorded(readVersion) {
		return domain.Block{}, domain.Conflict(apiv3.CodeStaleVersion, "Block version mismatch.", "Reload the deck and retry.")
	}
	answer := domain.DeckRoundAnswer{DeckID: blk.DeckID, Round: round, BlockID: blk.ID, ByAgent: humanAgentID, Status: status, At: now}
	if err := s.stores.RoundAnswers.SaveRoundAnswer(ctx, answer); err != nil {
		return domain.Block{}, err
	}
	answeredSince, err := s.stores.RoundAnswers.HasLaterHumanChoice(ctx, blk.ID, round)
	if err != nil {
		return domain.Block{}, err
	}
	if !answeredSince && !seen.Revised && blk.ArchivedAt == nil && blk.Version == seen.Version {
		current, err := s.stores.Blocks.UpdateBlockStatus(ctx, threadID, blk.ID, status, blk.Version, humanAgentID, nil, now)
		if err != nil {
			return domain.Block{}, err
		}
		if err := s.stores.RoundAnswers.KeepStatusOnRound(ctx, blk.ID, current.Version, round); err != nil {
			return domain.Block{}, err
		}
		seen.Version = current.Version
	}
	seen.Status = status
	return seen, nil
}

const maxBlockVerdicts = 200

// verdictOrder checks the list of verdicts and returns the order to write them in,
// by block ID, so that two concurrent calls lock the blocks the same way.
func verdictOrder(in []BlockVerdictInput) ([]int, error) {
	invalid := func(problem string) error {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"The list of verdicts is invalid.",
			fmt.Sprintf("Send between 1 and %d verdicts, one per block.", maxBlockVerdicts),
			apiv3.FieldProblem{Name: "verdicts", Problem: problem},
		)
	}
	if len(in) == 0 || len(in) > maxBlockVerdicts {
		return nil, invalid("wrong number of entries")
	}
	order := make([]int, len(in))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return cmp.Compare(in[a].BlockID, in[b].BlockID) })
	for i, at := range order {
		if in[at].BlockID <= 0 {
			return nil, invalid("block_id must be a positive integer")
		}
		if i > 0 && in[order[i-1]].BlockID == in[at].BlockID {
			return nil, invalid("a block appears twice")
		}
	}
	return order, nil
}

// normalizeBlockStatusInput trims a status and maps its legacy French spellings.
func normalizeBlockStatusInput(raw *string) *string {
	if raw == nil {
		return nil
	}
	st := strings.TrimSpace(*raw)
	switch st {
	case "retenu":
		st = "kept"
	case "a_refaire":
		st = "to_redo"
	case "ecarte":
		st = "discarded"
	case "a_voir":
		st = "to_review"
	}
	if st == "" {
		return nil
	}
	return &st
}

// blockForVerdict loads the block and its deck, refusing archived material.
func (s *Service) blockForVerdict(ctx context.Context, threadID, blockID int64, past bool) (domain.Block, domain.Deck, error) {
	blk, err := s.stores.Blocks.GetBlock(ctx, threadID, blockID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Block{}, domain.Deck{}, domain.NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID.")
		}
		return domain.Block{}, domain.Deck{}, err
	}
	deck, err := s.stores.Decks.GetDeck(ctx, threadID, blk.DeckID, true)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Block{}, domain.Deck{}, domain.NotFound(apiv3.CodeNotFound, "Deck not found.", "Verify the deck ID.")
		}
		return domain.Block{}, domain.Deck{}, err
	}
	originID := deck.OriginThreadID
	if originID <= 0 {
		originID = deck.ThreadID
	}
	if err := s.checkAttachedDeckEditableInThread(ctx, contentports.LockedBlockDeck{
		DeckID:     deck.ID,
		OriginID:   originID,
		IsOrigin:   deck.IsOrigin,
		AccessMode: deck.AccessMode,
		OwnerAgent: deck.OwnerAgent,
	}); err != nil {
		return domain.Block{}, domain.Deck{}, err
	}
	if deck.ArchivedAt != nil {
		return domain.Block{}, domain.Deck{}, domain.Conflict(apiv3.CodeDocumentArchived, "Cannot set verdict on a block in an archived deck.", "Restore the deck first.")
	}
	if blk.ArchivedAt != nil && !past {
		return domain.Block{}, domain.Deck{}, domain.Conflict(apiv3.CodeBlockArchived, "Cannot set verdict on an archived block.", "Restore the block first.")
	}
	return blk, deck, nil
}

func checkBlockVerdictAllowed(blk domain.Block, statusPtr *string, readVersion int) error {
	if blk.Type == "section" {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Section blocks do not have a verdict status.",
			"Set verdicts on text or attachment blocks instead.",
			apiv3.FieldProblem{Name: "block_id", Problem: "section blocks do not have a status"},
		)
	}
	if statusPtr == nil || (readVersion > 0 && readVersion != blk.Version) {
		return nil
	}
	if len(blk.Choices) == 0 {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"This panel asks no decision.",
			"Leave a remark on it instead.",
			apiv3.FieldProblem{Name: "status", Problem: "this panel has no choices"},
		)
	}
	if *statusPtr != "to_review" && !blockChoiceAllowed(blk.Choices, *statusPtr) {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Verdict %q is not among this panel's choices.", *statusPtr),
			"Pick one of the panel's choice keys.",
			apiv3.FieldProblem{Name: "status", Problem: "unknown choice key"},
		)
	}
	return nil
}

func blockChoiceAllowed(choices []domain.DeckChoice, status string) bool {
	for _, c := range choices {
		if c.Key == status || domain.NormalizeDeckChoiceKey(c.Key) == status {
			return true
		}
	}
	return false
}
