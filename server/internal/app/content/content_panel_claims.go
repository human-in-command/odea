package content

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type PanelClaimInput struct {
	ThreadID int64
	BlockID  int64
	Confirm  bool
	Name     func(domain.ActorIdentity) string
}

func (s *Service) TakePanel(ctx context.Context, actor domain.Actor, in PanelClaimInput) error {
	return s.claimPanel(ctx, actor, in, true)
}

func (s *Service) ReleasePanel(ctx context.Context, actor domain.Actor, in PanelClaimInput) error {
	return s.claimPanel(ctx, actor, in, false)
}

func (s *Service) claimPanel(ctx context.Context, actor domain.Actor, in PanelClaimInput, take bool) error {
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return domain.Forbidden(apiv3.CodeSessionsOnly, "Only an agent session writes a panel.", "Call this route from a session.")
	}
	if _, _, _, err := s.requireThreadWriter(ctx, actor, in.ThreadID); err != nil {
		return err
	}
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		lock, lockErr := s.stores.BlockEditReads.LockBlockDeckForEdit(txCtx, in.ThreadID, in.BlockID)
		if _, err := s.lockedBlockDeckEditable(txCtx, actor, in.ThreadID, lock, lockErr, blockNotFound()); err != nil {
			return err
		}
		panel, err := s.stores.PanelClaims.LockPanelClaim(txCtx, in.BlockID)
		if err != nil {
			return mapBlockNotFound(err)
		}
		if panel.Block.ID != in.BlockID {
			id := panel.Block.ID
			panel.Block.PanelID = &id
		}
		if ref := domain.CheckTakeable(panel.Block); ref != nil {
			return ref
		}
		if panel.DeckArchived != nil || panel.Block.ArchivedAt != nil {
			return domain.Conflict(apiv3.CodeDocumentArchived, "This panel or its document is archived.", "Restore it first.")
		}
		now := s.clock.Now().UTC()
		if !in.Confirm && domain.PanelHeldByOther(panel.Block, actor.SessionID, now) {
			return domain.PanelTakenRefusal(in.Name(panel.Block.Claim.Writer), *panel.Block.Claim.Since)
		}
		if !take {
			return s.stores.PanelClaims.SetPanelWriter(txCtx, in.BlockID, nil, nil)
		}
		session := actor.SessionID
		return s.stores.PanelClaims.SetPanelWriter(txCtx, in.BlockID, &session, &now)
	})
}

type panelWrite struct {
	blockID       int64
	sessionID     *int64
	keep          bool
	onOtherWriter func(panel domain.Block)
}

func (s *Service) settlePanelWrite(ctx context.Context, write panelWrite) error {
	panel, err := s.stores.PanelClaims.LockPanelClaim(ctx, write.blockID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	claim := panel.Block.Claim
	if claim.AnnouncedAt != nil {
		if err := s.stores.PanelClaims.MarkPanelWritten(ctx, panel.Block.ID); err != nil {
			return err
		}
	}
	if write.sessionID == nil || claim.SessionID == nil {
		return nil
	}
	if *claim.SessionID == *write.sessionID {
		if write.keep {
			now := s.clock.Now().UTC()
			return s.stores.PanelClaims.SetPanelWriter(ctx, panel.Block.ID, write.sessionID, &now)
		}
		return s.stores.PanelClaims.SetPanelWriter(ctx, panel.Block.ID, nil, nil)
	}
	if write.onOtherWriter != nil && domain.PanelHeldByOther(panel.Block, *write.sessionID, s.clock.Now().UTC()) {
		write.onOtherWriter(panel.Block)
	}
	return nil
}

func (s *Service) markPanelWritten(ctx context.Context, blockID int64) error {
	return s.settlePanelWrite(ctx, panelWrite{blockID: blockID})
}

func (s *Service) stampPanelProgress(blocks ...*domain.Block) {
	now := s.clock.Now().UTC()
	for _, b := range blocks {
		if b.PanelID == nil {
			b.Progress = domain.PanelProgressOf(*b, now)
		}
	}
}
