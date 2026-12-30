package content

import (
	"context"
	"maps"
	"slices"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// SetDeckQuestion writes what a deck asks, or removes it with nil. It takes the same
// rights as editing a panel of the deck, and returns the deck as it now reads.
func (s *Service) SetDeckQuestion(ctx context.Context, actor domain.Actor, threadID, deckID int64, raw *string) (domain.Deck, error) {
	if _, _, _, err := s.requireThreadWriter(ctx, actor, threadID); err != nil {
		return domain.Deck{}, err
	}
	question, ref := domain.ValidateDeckQuestion(raw)
	if ref != nil {
		return domain.Deck{}, ref
	}
	resolved := deckID
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		cur, err := s.getDeckResolvingLegacy(txCtx, threadID, deckID, true)
		if err != nil {
			return err
		}
		resolved = cur.ID
		if cur.ArchivedAt != nil {
			return domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
		}
		if err := s.checkDeckEditableInThreadTx(txCtx, actor, threadID, resolved, false); err != nil {
			return err
		}
		if !sameQuestion(cur.Question, question) {
			if err := s.openRoundForAuthor(txCtx, actor, resolved); err != nil {
				return err
			}
		}
		return s.stores.DeckMetadata.SetDeckQuestion(txCtx, resolved, question)
	})
	if err != nil {
		return domain.Deck{}, err
	}
	return s.GetDeck(ctx, actor, threadID, resolved, false)
}

func sameQuestion(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// DeckWaits says whose move each deck waits for and how many decisions it asks, for many
// decks at once: one bulk read, then the domain rules. filed marks decks filed as they stand.
func (s *Service) DeckWaits(ctx context.Context, decks []domain.Deck, filed map[int64]bool, read map[int64]domain.Deck) (map[int64]domain.DeckWait, error) {
	return s.deckWaits(ctx, decks, filed, read, nil)
}

// DeckTurns says whose move each deck waits for, for many decks at once, reusing the
// filed flags, versions read and answered decks the caller already loaded.
func (s *Service) DeckTurns(ctx context.Context, decks []domain.Deck, filed map[int64]bool, read map[int64]domain.Deck, answered map[int64]bool) (map[int64]domain.DeckTurn, error) {
	waits, err := s.deckWaits(ctx, decks, filed, read, answered)
	if err != nil {
		return nil, err
	}
	turns := make(map[int64]domain.DeckTurn, len(waits))
	for id, wait := range waits {
		turns[id] = wait.Turn
	}
	return turns, nil
}

func (s *Service) deckWaits(ctx context.Context, decks []domain.Deck, filed map[int64]bool, read map[int64]domain.Deck, answered map[int64]bool) (map[int64]domain.DeckWait, error) {
	out := make(map[int64]domain.DeckWait, len(decks))
	var reads []domain.Deck
	for _, dk := range decks {
		if filed[dk.ID] || !domain.DeckTurnNeedsBlocks(domain.DeckState(dk.State), dk.Round, dk.Audience, dk.ArchivedAt != nil) {
			out[dk.ID] = domain.DeckWait{Turn: domain.DeckTurnNone}
			continue
		}
		reads = append(reads, dk)
	}
	if len(reads) == 0 {
		return out, nil
	}
	seen, read, err := s.seenDecks(ctx, reads, read)
	if err != nil {
		return nil, err
	}
	if answered, err = s.answeredUnderDraft(ctx, read, answered); err != nil {
		return nil, err
	}
	for id, view := range seen {
		out[id] = waitOfDeck(view, answered[id])
	}
	return out, nil
}

func (s *Service) DeckReadings(ctx context.Context, inputs []domain.DeckReadingInput, read map[int64]domain.Deck, now time.Time) (map[int64]domain.DeckReading, error) {
	var reads []domain.Deck
	var draftIDs []int64
	for _, in := range inputs {
		dk := in.Deck
		if domain.DeckTurnNeedsBlocks(domain.DeckState(dk.State), dk.Round, dk.Audience, dk.ArchivedAt != nil) {
			reads = append(reads, dk)
		}
		if domain.DeckState(dk.State) == domain.DeckStateDraft && dk.Audience != "agents" && dk.ArchivedAt == nil {
			draftIDs = append(draftIDs, dk.ID)
		}
	}
	var seen map[int64]seenDeck
	answered := map[int64]bool{}
	if len(reads) > 0 {
		var err error
		if seen, read, err = s.seenDecks(ctx, reads, read); err != nil {
			return nil, err
		}
		if answered, err = s.answeredUnderDraft(ctx, read, nil); err != nil {
			return nil, err
		}
	}
	var prepBlocks map[int64][]domain.Block
	if len(draftIDs) > 0 && s.stores.DeckBulk != nil {
		var err error
		if prepBlocks, err = s.stores.DeckBulk.ListDeckPreparationBlocks(ctx, draftIDs); err != nil {
			return nil, err
		}
	}
	out := make(map[int64]domain.DeckReading, len(inputs))
	for _, in := range inputs {
		reading := domain.DeckReading{Wait: domain.DeckWait{Turn: domain.DeckTurnNone}}
		facts := in.Reader
		view, shown := seen[in.Deck.ID]
		if shown {
			facts.Panels = view.panels()
		}
		reading.Reader = domain.DeckReaderOf(facts, now)
		if shown && reading.Reader.State != domain.DeckReaderFiled {
			reading.Wait = waitOfDeck(view, answered[in.Deck.ID])
		}
		if domain.DeckState(in.Deck.State) == domain.DeckStateDraft && in.Deck.Audience != "agents" && in.Deck.ArchivedAt == nil {
			draftDeck := in.Deck
			draftDeck.Blocks = prepBlocks[in.Deck.ID]
			reading.Preparation = domain.DeckPreparationOf(draftDeck, now)
		}
		out[in.Deck.ID] = reading
	}
	return out, nil
}

type seenDeck struct {
	full       domain.Deck
	newBlocks  []domain.Block
	narrowed   bool
	underDraft bool
}

func (v seenDeck) panels() []domain.Block {
	if v.narrowed {
		return v.newBlocks
	}
	return v.full.Blocks
}

func (s *Service) seenDecks(ctx context.Context, reads []domain.Deck, read map[int64]domain.Deck) (map[int64]seenDeck, map[int64]domain.Deck, error) {
	ids := make([]int64, 0, len(reads))
	for _, dk := range reads {
		ids = append(ids, dk.ID)
	}
	facts, err := s.stores.DeckBulk.ListDeckTurnFacts(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	if read == nil {
		if read, err = s.VersionsReadUnderADraft(ctx, reads); err != nil {
			return nil, nil, err
		}
	}
	shown, versions := shownDecks(reads, facts, read)
	narrowed, err := s.narrowToNewVersions(ctx, shown, versions)
	if err != nil {
		return nil, nil, err
	}
	out := make(map[int64]seenDeck, len(shown))
	for id, dk := range shown {
		blocks, isNarrowed := narrowed[id]
		_, underDraft := read[id]
		out[id] = seenDeck{full: dk, newBlocks: blocks, narrowed: isNarrowed, underDraft: underDraft}
	}
	return out, read, nil
}

func (s *Service) answeredUnderDraft(ctx context.Context, read map[int64]domain.Deck, answered map[int64]bool) (map[int64]bool, error) {
	if answered != nil {
		return answered, nil
	}
	answered = map[int64]bool{}
	if len(read) == 0 {
		return answered, nil
	}
	loaded, err := s.stores.Decks.AnsweredDecks(ctx, slices.Collect(maps.Keys(read)))
	if err != nil {
		return nil, err
	}
	return loaded, nil
}

func shownDecks(reads []domain.Deck, facts, read map[int64]domain.Deck) (map[int64]domain.Deck, map[int64]int) {
	shown := make(map[int64]domain.Deck, len(reads))
	versions := make(map[int64]int, len(reads))
	for _, dk := range reads {
		f := facts[dk.ID]
		dk.Blocks, dk.GlobalRemarks = f.Blocks, f.GlobalRemarks
		versions[dk.ID] = dk.Round
		if past, ok := read[dk.ID]; ok {
			dk.Blocks = domain.WithRemarksOf(past.Blocks, f.Blocks)
			versions[dk.ID] = dk.Round - 1
		}
		shown[dk.ID] = dk
	}
	return shown, versions
}

func waitOfDeck(view seenDeck, answered bool) domain.DeckWait {
	dk := view.full
	dk.Blocks = view.panels()
	turn := domain.DeckTurnInputOf(dk, false)
	turn.FollowUp = domain.DeckAsksFollowUp(view.full)
	turn.Unanswered = view.underDraft && !answered
	wait := domain.DeckWait{Turn: domain.DeckTurnOf(turn), Decisions: domain.DeckDecisions(dk.Blocks)}
	if view.narrowed {
		open := domain.OpenChoices(dk.Blocks)
		wait.ToReview = &open
	}
	return wait
}

func (s *Service) narrowToNewVersions(ctx context.Context, shown map[int64]domain.Deck, versions map[int64]int) (map[int64][]domain.Block, error) {
	var later []int64
	for id, version := range versions {
		if version > 1 {
			later = append(later, id)
		}
	}
	if len(later) == 0 {
		return nil, nil
	}
	slices.Sort(later)
	sends, err := s.stores.DeckBulk.ListDeckSends(ctx, later)
	if err != nil {
		return nil, err
	}
	since := make(map[int64]int, len(later))
	for _, id := range later {
		if sent := domain.LastSentVersion(sends[id], versions[id]); sent > 0 {
			since[id] = sent
		}
	}
	if len(since) == 0 {
		return nil, nil
	}
	bases, err := s.stores.DeckBulk.ListVersionsRead(ctx, since)
	if err != nil {
		return nil, err
	}
	for id, dk := range bases {
		if err := s.decryptDeckBlocks(&dk); err != nil {
			return nil, err
		}
		bases[id] = dk
	}
	narrowed := make(map[int64][]domain.Block, len(since))
	for id := range since {
		dk := shown[id]
		view := domain.NewDeckVersionView(domain.DeckVersionViewInput{
			Shown: dk.Blocks, Base: bases[id].Blocks, Sends: sends[id], Version: versions[id],
			PendingParts: domain.PendingParts(dk.Blocks, sends[id], versions[id]),
			RepliedParts: domain.RepliedParts(dk.Blocks, sends[id], versions[id]), HumanAgentIDs: humanChoosers(dk.Blocks, bases[id].Blocks),
		})
		if view != nil {
			narrowed[id] = domain.VisibleBlocks(dk.Blocks, view)
		}
	}
	return narrowed, nil
}

func humanChoosers(sets ...[]domain.Block) []int64 {
	var ids []int64
	for _, blocks := range sets {
		for _, b := range blocks {
			if domain.IsHumanAgentType(b.UpdatedByActor.AgentType) {
				ids = append(ids, b.UpdatedBy)
			}
		}
	}
	return ids
}

func (s *Service) VersionsReadUnderADraft(ctx context.Context, decks []domain.Deck) (map[int64]domain.Deck, error) {
	rounds := make(map[int64]int)
	for _, dk := range decks {
		if domain.DeckState(dk.State) == domain.DeckStateDraft && dk.Round > 1 && dk.Audience != "agents" {
			rounds[dk.ID] = dk.Round - 1
		}
	}
	if len(rounds) == 0 {
		return map[int64]domain.Deck{}, nil
	}
	bases, err := s.stores.DeckBulk.ListVersionsRead(ctx, rounds)
	if err != nil {
		return nil, err
	}
	for id, dk := range bases {
		if err := s.decryptDeckBlocks(&dk); err != nil {
			return nil, err
		}
		bases[id] = dk
	}
	return bases, nil
}

// DeckTurn says whose move a deck waits for, for the actor reading it. blocksLoaded
// tells that deck carries its blocks and remarks; otherwise they are read only when the
// turn can be other than none.
func (s *Service) DeckTurn(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck, blocksLoaded bool) (domain.DeckTurn, error) {
	state := domain.DeckState(deck.State)
	if !domain.DeckTurnNeedsBlocks(state, deck.Round, deck.Audience, deck.ArchivedAt != nil) {
		return domain.DeckTurnNone, nil
	}
	filed := false
	if actor.UserID > 0 {
		read, found, err := s.stores.DeckReads.GetDeckReadState(ctx, actor.UserID, deck.ID)
		if err != nil {
			return domain.DeckTurnNone, err
		}
		filed = found && read.FiledAt != nil
	}
	if state == domain.DeckStateDraft || deck.Round > 1 {
		deck.ThreadID = threadID
		waits, err := s.DeckWaits(ctx, []domain.Deck{deck}, map[int64]bool{deck.ID: filed}, nil)
		if err != nil {
			return domain.DeckTurnNone, err
		}
		return waits[deck.ID].Turn, nil
	}
	if !blocksLoaded {
		full, err := s.GetDeck(ctx, actor, threadID, deck.ID, false)
		if err != nil {
			return domain.DeckTurnNone, err
		}
		deck = full
	}
	return domain.DeckTurnOf(domain.DeckTurnInputOf(deck, filed)), nil
}
