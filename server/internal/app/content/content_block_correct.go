package content

import (
	"context"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

// CorrectBlockInput carries one correction of a block by a human operator.
type CorrectBlockInput struct {
	ThreadID     int64
	BlockID      int64
	HumanAgentID int64
	Operation    string
	Version      int
	Content      *string
	Caption      *string
	Reason       *string
}

type correctionRun struct {
	blockID      int64
	deckID       int64
	threadID     int64
	humanAgentID int64
	operation    string
	now          time.Time
}

// correctionWrite is what a correction writes: the payload of its accepted
// proposal, and the new state of the block.
type correctionWrite struct {
	content, caption       *string
	newContent, newCaption *string
	newStatus              *string
	newArchAt              *time.Time
	newArchBy              *int64
}

// CorrectBlock applies an edit or an archive to a block as an accepted proposal,
// in one transaction, and returns the proposal id.
func (s *Service) CorrectBlock(ctx context.Context, actor domain.Actor, in CorrectBlockInput) (int64, []string, error) {
	if in.Operation != "edit" && in.Operation != "archive" {
		return 0, nil, domain.InvalidInput(apiv3.CodeInvalidField, "Invalid proposal operation.", "Use 'edit' or 'archive'.")
	}
	now := s.clock.Now().UTC()
	var propID int64
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		lock, lockErr := s.stores.BlockCorrections.LockCorrectionBlockDeck(txCtx, in.ThreadID, in.BlockID)
		deckID, err := s.lockedBlockDeckEditable(txCtx, actor, in.ThreadID, lock, lockErr, blockNotFound())
		if err != nil {
			return err
		}
		st, err := s.stores.BlockCorrections.LoadBlockCorrectionState(txCtx, in.BlockID)
		if err != nil {
			return mapBlockNotFound(err)
		}
		if err := checkBlockCorrection(st, in.Version); err != nil {
			return err
		}
		run := correctionRun{blockID: in.BlockID, deckID: deckID, threadID: in.ThreadID, humanAgentID: in.HumanAgentID, operation: in.Operation, now: now}
		plan, err := planCorrection(st, run, in.Content, in.Caption)
		if err != nil {
			return err
		}
		propID, err = s.stores.BlockCorrections.InsertAcceptedCorrectionProposal(txCtx, contentports.BlockCorrectionProposal{
			BlockID: run.blockID, DeckID: run.deckID, ThreadID: run.threadID, Operation: run.operation,
			Content: plan.content, Caption: plan.caption, Reason: in.Reason,
			VersionBase: st.Version, HumanAgentID: run.humanAgentID, At: run.now,
		})
		if err != nil {
			return err
		}
		return s.writeCorrection(txCtx, run, st, plan, propID)
	})
	if err != nil {
		return 0, nil, err
	}
	woken := s.warnBlockAuthor(ctx, actor, in.ThreadID, in.BlockID, func(who string, bid int64, subject string) string {
		return domain.LineBlockCorrection(who, bid, in.ThreadID, subject)
	})
	return propID, woken, nil
}

// writeCorrection writes the new state of the block, keeps it in the block's
// history, and settles the panel the block opens.
func (s *Service) writeCorrection(ctx context.Context, run correctionRun, st contentports.BlockCorrectionState, plan correctionWrite, propID int64) error {
	if err := s.stores.BlockCorrections.ApplyBlockCorrection(ctx, contentports.BlockCorrectionWrite{
		BlockID: run.blockID, Content: plan.newContent, Caption: plan.newCaption, Status: plan.newStatus,
		ArchivedAt: plan.newArchAt, ArchivedBy: plan.newArchBy, Version: st.Version + 1,
		HumanAgentID: run.humanAgentID, At: run.now,
	}); err != nil {
		return err
	}
	if err := s.stores.BlockCorrections.InsertCorrectionBlockVersion(ctx, contentports.BlockCorrectionVersion{
		BlockID: run.blockID, Version: st.Version + 1, Operation: run.operation,
		Content: plan.newContent, AttachmentID: st.AttachmentID, Caption: plan.newCaption,
		Position: st.Position, Archived: run.operation == "archive", Status: plan.newStatus,
		ProposalID: propID, HumanAgentID: run.humanAgentID, At: run.now,
	}); err != nil {
		return err
	}
	// archives the contents of the panel the block opens, or asks the panel to be
	// looked at again when the block is edited
	if run.operation == "archive" {
		return s.stores.BlockPanels.ArchivePanelContents(ctx, run.blockID, run.humanAgentID, nil, run.now)
	}
	if err := s.markPanelWritten(ctx, run.blockID); err != nil {
		return err
	}
	return s.askPanelAgain(ctx, run.blockID, run.humanAgentID, nil, run.now, sentBack)
}

// checkBlockCorrection refuses a correction the locked block state does not allow.
func checkBlockCorrection(st contentports.BlockCorrectionState, version int) error {
	if st.DeckArchived != nil {
		return domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
	}
	if st.Archived != nil {
		return domain.Conflict(apiv3.CodeBlockArchived, "Cannot edit an archived block.", "Restore the block first.")
	}
	if version > 0 && version != st.Version {
		return domain.Conflict(apiv3.CodeStaleVersion, fmt.Sprintf("Block version mismatch: expected %d, current is %d.", version, st.Version), "Reload the block and retry.")
	}
	return nil
}

// planCorrection decides what the correction writes. It has no side effect.
// An archive clears the payload; an edit trims an attachment caption, or
// validates and normalizes the content of a text, section or list block.
func planCorrection(st contentports.BlockCorrectionState, run correctionRun, content, caption *string) (correctionWrite, error) {
	plan := correctionWrite{
		content:    content,
		caption:    caption,
		newContent: st.Content,
		newCaption: st.Caption,
		newStatus:  st.Status,
	}
	if run.operation == "archive" {
		plan.content = nil
		plan.caption = nil
		plan.newArchAt = &run.now
		plan.newArchBy = &run.humanAgentID
		return plan, nil
	}
	if domain.BlockType(st.Type) == domain.BlockTypeAttachment {
		if caption != nil {
			c := strings.TrimSpace(*caption)
			if c == "" {
				plan.newCaption = nil
				plan.caption = nil
			} else {
				plan.newCaption = &c
				plan.caption = &c
			}
		}
		plan.content = nil
	} else {
		if content == nil || strings.TrimSpace(*content) == "" {
			return correctionWrite{}, domain.InvalidInput(apiv3.CodeInvalidField, "Block content cannot be empty.", "Provide updated content.")
		}
		if domain.BlockType(st.Type) == domain.BlockTypeSection {
			if _, ref := domain.ValidateSectionContent(*content); ref != nil {
				return correctionWrite{}, ref
			}
		}
		c := strings.ReplaceAll(*content, "\r\n", "\n")
		plan.newContent = &c
		plan.content = &c
		plan.caption = nil
	}
	plan.newStatus = requeuedBlockStatus(plan.newStatus)
	return plan, nil
}
