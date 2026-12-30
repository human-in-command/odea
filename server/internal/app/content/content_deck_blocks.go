package content

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// Review deck blocks: detail, addition, status, remarks and proposals.

type AddBlockInput struct {
	Type          string
	Content       string
	AttachmentID  *int64
	Caption       string
	Choices       []domain.DeckChoice
	Recommended   *int   // 1-based index of the recommended choice; nil: none
	Beside        bool   // beside the panel before it, below otherwise
	Panel         *int64 // the block that opens the panel this one joins; nil: a panel of its own
	After         *int64
	Confirm       bool
	ToWrite       bool
	Keep          bool
	OnOtherWriter func(panel domain.Block)
}

type AddBlockRemarkInput struct {
	Body          string
	Anchor        []byte
	AnchorVersion *int
	ReplyTo       *int64
	Round         *int
}

type CreateBlockProposalInput struct {
	Operation   string
	Content     *string
	Caption     *string
	Reason      *string
	VersionBase int
}

func (s *Service) AddBlock(ctx context.Context, actor domain.Actor, threadID, deckID int64, in AddBlockInput) (domain.Block, error) {
	_, agentID, sessionID, err := s.requireThreadWriter(ctx, actor, threadID)
	if err != nil {
		return domain.Block{}, err
	}
	blockType, ref := domain.NormalizeBlockType(in.Type)
	if ref != nil {
		return domain.Block{}, ref
	}
	contentPtr, captionPtr, attIDPtr, ref := blockPayloadFromInput(blockType, in)
	if ref != nil {
		return domain.Block{}, ref
	}

	choices, ref := domain.ValidateBlockChoices(blockType, in.Choices)
	if ref != nil {
		return domain.Block{}, ref
	}
	if ref := domain.ValidateRecommended(in.Recommended, choices); ref != nil {
		return domain.Block{}, ref
	}
	if in.ToWrite {
		if ref := domain.CheckToWrite(blockType, in.Content, in.AttachmentID != nil || in.Caption != "", len(choices) > 0, in.Panel != nil); ref != nil {
			return domain.Block{}, ref
		}
	}
	if in.Panel != nil {
		if ref := domain.CheckPanelContent(blockType, len(choices) > 0, in.Beside, in.After != nil); ref != nil {
			return domain.Block{}, ref
		}
	}
	if in.Beside {
		if ref := domain.CheckBesideType(blockType); ref != nil {
			return domain.Block{}, ref
		}
	}

	now := s.clock.Now().UTC()
	var created domain.Block
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		created, err = s.addBlockInTx(txCtx, actor, threadID, deckID, in, blockType, choices, contentPtr, captionPtr, attIDPtr, agentID, sessionID, now)
		return err
	})
	if err != nil {
		return domain.Block{}, err
	}
	if err := s.decryptBlockAttachment(created.Attachment); err != nil {
		return domain.Block{}, err
	}
	s.stampPanelProgress(&created)
	return created, nil
}

// addBlockInTx runs the transactional part of AddBlock: deck checks, round,
// anchor resolution, block creation and nature refresh.
func (s *Service) addBlockInTx(ctx context.Context, actor domain.Actor, threadID, deckID int64, in AddBlockInput, blockType string, choices []domain.DeckChoice, contentPtr, captionPtr *string, attIDPtr *int64, agentID int64, sessionID *int64, now time.Time) (domain.Block, error) {
	deck, err := s.addBlockDeck(ctx, actor, threadID, &deckID, in, choices)
	if err != nil {
		return domain.Block{}, err
	}
	blockRound, err := s.openNextVersion(ctx, actor, deck.ID)
	if err != nil {
		return domain.Block{}, err
	}
	if err := s.ensureAddBlockAttachment(ctx, threadID, attIDPtr); err != nil {
		return domain.Block{}, err
	}
	after := in.After
	if in.Panel != nil {
		if ref := domain.CheckPanelOpen(deck.Blocks, *in.Panel); ref != nil {
			return domain.Block{}, ref
		}
		after = in.Panel
	}
	targetPos, err := s.addBlockTargetPosition(ctx, threadID, deckID, after, deck.Blocks)
	if err != nil {
		return domain.Block{}, err
	}
	var announced domain.PanelClaim
	if in.ToWrite {
		announced.AnnouncedAt = &now
	}
	b, err := s.stores.Blocks.CreateBlock(ctx, domain.Block{
		Claim:          announced,
		Status:         domain.UndecidedBlockStatus(choices),
		Choices:        choices,
		Recommended:    in.Recommended,
		Beside:         &in.Beside,
		PanelID:        in.Panel,
		DeckID:         deckID,
		ThreadID:       deck.OriginThreadID,
		Position:       targetPos,
		Round:          blockRound,
		Type:           blockType,
		Content:        contentPtr,
		AttachmentID:   attIDPtr,
		Caption:        captionPtr,
		CreatedBy:      agentID,
		CreatedSession: sessionID,
		OwnerAgent:     agentID,
	}, now)
	if err != nil {
		return domain.Block{}, err
	}
	if in.Panel != nil {
		if err := s.askPanelAgainForAuthor(ctx, actor, deckID, b.ID, agentID, sessionID, now); err != nil {
			return domain.Block{}, err
		}
		if err := s.settlePanelWrite(ctx, panelWrite{blockID: b.ID, sessionID: sessionID, keep: in.Keep, onOtherWriter: in.OnOtherWriter}); err != nil {
			return domain.Block{}, err
		}
	}
	if err := s.stores.DeckMetadata.RefreshDeckNature(ctx, deckID); err != nil {
		return domain.Block{}, err
	}
	return b, nil
}

// checkRemarkReplyTo verifies a remark reply target lives in the same deck
// and originates from a thread readable by actor, returning a uniform 404
// when absent, cross-deck, or unreadable.
func (s *Service) checkRemarkReplyTo(ctx context.Context, actor domain.Actor, threadID int64, replyTo *int64, deckID int64) error {
	if replyTo == nil {
		return nil
	}
	if *replyTo <= 0 {
		return domain.InvalidInput(
			apiv3.CodeUnknownReplyTo,
			"Remark reply_to must be a positive remark ID.",
			"Provide a valid remark ID from the same document.",
			apiv3.FieldProblem{Name: "reply_to", Problem: "must be a positive integer"},
		)
	}
	parentDeckID, parentThreadID, err := s.stores.BlockFeedback.GetRemarkScope(ctx, *replyTo)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return remarkReplyToNotFound(*replyTo)
		}
		return err
	}
	if parentDeckID != deckID {
		return remarkReplyToNotFound(*replyTo)
	}
	readable, err := s.FilterReadableThreadIDs(ctx, actor, threadID, []int64{parentThreadID})
	if err != nil {
		return err
	}
	if !readable[parentThreadID] {
		return remarkReplyToNotFound(*replyTo)
	}
	return nil
}

func remarkReplyToNotFound(replyToID int64) error {
	return domain.NotFound(
		apiv3.CodeUnknownReplyTo,
		fmt.Sprintf("Remark %d was not found in this document.", replyToID),
		"Reply to a remark you can read in the same document.",
	)
}

func (s *Service) versionRead(ctx context.Context, threadID int64, blk domain.Block, round int) (*int, error) {
	deck, _, err := s.stores.Decks.GetDeckForRound(ctx, threadID, blk.DeckID, true, round)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(deck.Blocks, func(b domain.Block) bool { return b.ID == blk.ID }); i >= 0 {
		blk = deck.Blocks[i]
	}
	if blk.Version <= 0 {
		return nil, nil
	}
	return &blk.Version, nil
}

// remarkRound returns the round a remark is attached to: the round the human reads
// (see domain.DeckReviewClose); it defaults to 1.
func (s *Service) remarkRound(ctx context.Context, threadID int64, blk domain.Block, named *int) (int, error) {
	remarkRound := blk.Round
	dk, err := s.stores.Decks.GetDeck(ctx, threadID, blk.DeckID, true)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return 0, err
	}
	if err == nil && dk.Round > 0 {
		remarkRound = domain.ReaderRound(dk.State, dk.Round, named)
	}
	if remarkRound <= 0 {
		remarkRound = 1
	}
	return remarkRound, nil
}

func remarkAuthor(actor domain.Actor, agentID int64, sessionID *int64) domain.ActorIdentity {
	author := domain.ActorIdentity{
		AgentID:     agentID,
		Name:        actor.AgentName,
		Machine:     actor.MachineName,
		AgentType:   actor.AgentType,
		Repo:        actor.Repo,
		SessionID:   sessionID,
		SessionCode: actor.SessionCode,
	}
	if actor.Kind == domain.ActorOperator {
		author.Name = actor.UserLogin
		author.Machine = domain.HumanAddressSuffix
		author.AgentType = "human"
	}
	return author
}

func (s *Service) AddBlockRemark(ctx context.Context, actor domain.Actor, threadID, blockID int64, in AddBlockRemarkInput) (domain.BlockRemark, []string, error) {
	reviewing, err := s.isHumanReviewingHumanDeck(ctx, actor, threadID, blockID)
	if err != nil {
		return domain.BlockRemark{}, nil, err
	}
	_, agentID, sessionID, err := s.requireThreadWriter(ctx, actor, threadID)
	if err != nil {
		return domain.BlockRemark{}, nil, err
	}
	body := strings.TrimSpace(in.Body)
	bodyRunes := utf8.RuneCountInString(body)
	if bodyRunes < domain.RemarkBodyMinLen || bodyRunes > domain.RemarkBodyMaxLen {
		return domain.BlockRemark{}, nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Remark body must be between 1 and 200,000 characters.",
			"Provide a non-empty remark up to 200,000 characters.",
			apiv3.FieldProblem{Name: "body", Problem: "must be between 1 and 200,000 characters"},
		)
	}

	var (
		created   domain.BlockRemark
		draftDeck *domain.Deck
	)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		blk, err := s.stores.Blocks.GetBlock(txCtx, threadID, blockID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID.")
			}
			return err
		}
		if err := s.checkRemarkReplyTo(txCtx, actor, threadID, in.ReplyTo, blk.DeckID); err != nil {
			return err
		}
		ver, now, err := s.lockDeckThenClock(txCtx, blk.DeckID)
		if err != nil {
			return err
		}
		if reviewing && domain.DeckHiddenAsDraft(string(ver.State), ver.Round) && s.stores.Decks != nil {
			draft, derr := s.stores.Decks.GetDeck(txCtx, threadID, blk.DeckID, false)
			if derr != nil {
				return derr
			}
			draftDeck = &draft
		}
		remarkRound, err := s.remarkRound(txCtx, threadID, blk, in.Round)
		if err != nil {
			return err
		}
		bID := blk.ID
		anchorVersion := in.AnchorVersion
		if len(in.Anchor) > 0 && anchorVersion == nil {
			if anchorVersion, err = s.versionRead(txCtx, threadID, blk, remarkRound); err != nil {
				return err
			}
		}
		rm, err := s.stores.BlockFeedback.CreateBlockRemark(txCtx, domain.BlockRemark{
			BlockID:       &bID,
			DeckID:        blk.DeckID,
			ThreadID:      threadID,
			Round:         remarkRound,
			ReplyTo:       in.ReplyTo,
			Body:          body,
			ByAgent:       agentID,
			BySession:     sessionID,
			Anchor:        in.Anchor,
			AnchorVersion: anchorVersion,
		}, now)
		if err != nil {
			return err
		}
		rm.Author = remarkAuthor(actor, agentID, sessionID)
		created = rm
		return nil
	})
	if err != nil {
		return domain.BlockRemark{}, nil, err
	}
	woken := []string{}
	if !reviewing {
		woken = s.warnBlockAuthor(ctx, actor, threadID, blockID, func(who string, bid int64, subject string) string {
			return domain.LineBlockRemark(who, bid, threadID, subject)
		})
	} else if draftDeck != nil {
		woken = s.warnDeckOwnerOfRemark(ctx, actor, threadID, *draftDeck)
	}
	return created, woken, nil
}

// blockProposalPayload normalizes the editable payload of a block proposal:
// content and caption on edit operations, and the optional reason.
func blockProposalPayload(op string, in CreateBlockProposalInput) (*string, *string, *string, *domain.Refusal) {
	var contentPtr, captionPtr, reasonPtr *string
	if op == "edit" {
		if in.Content != nil {
			c, ref := domain.ValidateDocumentContent(*in.Content)
			if ref != nil {
				return nil, nil, nil, ref
			}
			contentPtr = &c
		}
		if in.Caption != nil {
			capPtr, ref := domain.ValidateBlockCaption(*in.Caption)
			if ref != nil {
				return nil, nil, nil, ref
			}
			captionPtr = capPtr
		}
	}
	reasonPtr, ref := domain.ValidateProposalReason(in.Reason)
	if ref != nil {
		return nil, nil, nil, ref
	}
	return contentPtr, captionPtr, reasonPtr, nil
}

func (s *Service) CreateBlockProposal(ctx context.Context, actor domain.Actor, threadID, blockID int64, in CreateBlockProposalInput) (domain.BlockProposal, []string, error) {
	_, agentID, sessionID, err := s.requireThreadWriter(ctx, actor, threadID)
	if err != nil {
		return domain.BlockProposal{}, nil, err
	}
	op := strings.ToLower(strings.TrimSpace(in.Operation))
	if op == "" {
		op = "edit"
	}
	if op != "edit" && op != "archive" {
		return domain.BlockProposal{}, nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Proposal operation must be 'edit' or 'archive'.",
			"Specify 'edit' or 'archive'.",
			apiv3.FieldProblem{Name: "operation", Problem: "must be edit or archive"},
		)
	}
	contentPtr, captionPtr, reasonPtr, ref := blockProposalPayload(op, in)
	if ref != nil {
		return domain.BlockProposal{}, nil, ref
	}

	now := s.clock.Now().UTC()
	var created domain.BlockProposal
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		blk, err := s.stores.Blocks.GetBlock(txCtx, threadID, blockID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID.")
			}
			return err
		}
		if op == "edit" && blk.Type == "section" && contentPtr != nil {
			validated, ref := domain.ValidateSectionContent(*contentPtr)
			if ref != nil {
				return ref
			}
			contentPtr = &validated
		}
		verBase := in.VersionBase
		if verBase <= 0 {
			verBase = blk.Version
		}
		prop, err := s.stores.BlockFeedback.CreateBlockProposal(txCtx, domain.BlockProposal{
			BlockID:     blk.ID,
			DeckID:      blk.DeckID,
			ThreadID:    threadID,
			Operation:   op,
			Content:     contentPtr,
			Caption:     captionPtr,
			Reason:      reasonPtr,
			VersionBase: verBase,
			ByAgent:     agentID,
			BySession:   sessionID,
		}, now)
		if err != nil {
			return err
		}
		created = prop
		return nil
	})
	if err != nil {
		return domain.BlockProposal{}, nil, err
	}
	woken := s.warnBlockAuthor(ctx, actor, threadID, blockID, func(who string, bid int64, subject string) string {
		return domain.LineBlockProposal(who, created.ID, bid, threadID, subject)
	})
	return created, woken, nil
}

// ListBlockProposals returns proposals attached to a block, filtered to
// threads readable by actor.
func (s *Service) ListBlockProposals(ctx context.Context, actor domain.Actor, threadID, blockID int64) ([]domain.BlockProposal, error) {
	if _, err := s.requireThreadReadable(ctx, actor, threadID); err != nil {
		return nil, err
	}
	props, err := s.stores.BlockFeedback.ListBlockProposals(ctx, threadID, blockID)
	if err != nil {
		return nil, err
	}
	candidateTIDs := make([]int64, 0, len(props))
	for _, p := range props {
		candidateTIDs = append(candidateTIDs, p.ThreadID)
	}
	readable, err := s.FilterReadableThreadIDs(ctx, actor, threadID, candidateTIDs)
	if err != nil {
		return nil, err
	}
	return domain.FilterBlockProposalsByReadableThreads(props, readable), nil
}
