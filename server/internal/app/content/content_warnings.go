package content

import (
	"context"
	"errors"
	"slices"
	"strings"

	"odea/server/internal/domain"
)

// IsBlockInHumanDeck reports whether blockID belongs to a human-audience deck
// attached to threadID, falling back to detail/deck lookups when needed. The
// caller asks before writing: a failed read refuses the write.
func (s *Service) IsBlockInHumanDeck(ctx context.Context, actor domain.Actor, threadID, blockID int64) (bool, error) {
	audience, err := s.stores.Warnings.GetBlockDeckAudience(ctx, threadID, blockID)
	if err == nil {
		return strings.EqualFold(strings.TrimSpace(audience), "human"), nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return false, domain.Unavailable(err)
	}
	blk, err := s.GetBlockDetail(ctx, actor, threadID, blockID)
	if err != nil {
		return false, unlessAbsent(err)
	}
	deck, err := s.GetDeck(ctx, actor, threadID, blk.DeckID, false)
	if err != nil {
		return false, unlessAbsent(err)
	}
	return strings.EqualFold(strings.TrimSpace(deck.Audience), "human"), nil
}

// unlessAbsent keeps a failure and drops the answers "not found" and "not
// yours": the write that follows refuses those itself.
func unlessAbsent(err error) error {
	if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrForbidden) {
		return nil
	}
	return domain.Unavailable(err)
}

// WarnProposalAuthor sends a targeted breadcrumb to the author of a decided
// proposal and returns the notified agent names.
func (s *Service) WarnProposalAuthor(ctx context.Context, actor domain.Actor, threadID, proposalID int64, accepted bool) ([]string, error) {
	woken := []string{}
	proposer, err := s.stores.Warnings.GetProposalProposer(ctx, threadID, proposalID)
	if err != nil {
		return woken, err
	}
	name, err := s.WarnAgent(ctx, actor, threadID, proposer.ByAgent, proposer.BySession, func(who, subject string) string {
		return domain.LineProposalDecision(who, proposalID, proposer.BlockID, accepted, threadID, subject)
	})
	if err == nil && name != "" {
		woken = append(woken, name)
	}
	return woken, nil
}

func (s *Service) isHumanReviewingHumanDeck(ctx context.Context, actor domain.Actor, threadID, blockID int64) (bool, error) {
	if actor.Kind != domain.ActorOperator || s.stores.Warnings == nil {
		return false, nil
	}
	return s.IsBlockInHumanDeck(ctx, actor, threadID, blockID)
}

func (s *Service) warnBlockAuthor(ctx context.Context, actor domain.Actor, threadID, blockID int64, line func(who string, blockID int64, subject string) string) []string {
	woken := []string{}
	if s.stores.Blocks == nil || s.stores.Breadcrumbs == nil {
		return woken
	}
	blk, err := s.GetBlockDetail(ctx, actor, threadID, blockID)
	if err != nil {
		return woken
	}
	name, err := s.WarnAgent(ctx, actor, threadID, blk.CreatedBy, blk.CreatedSession, func(who, subject string) string {
		return line(who, blk.ID, subject)
	})
	if err == nil && name != "" {
		woken = append(woken, name)
	}
	return woken
}

func (s *Service) warnProposalAuthorBestEffort(ctx context.Context, actor domain.Actor, threadID, proposalID int64, accepted bool) []string {
	if s.stores.Warnings == nil || s.stores.Breadcrumbs == nil {
		return []string{}
	}
	woken, err := s.WarnProposalAuthor(ctx, actor, threadID, proposalID, accepted)
	if err != nil {
		return []string{}
	}
	return woken
}

func (s *Service) answeredBefore(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck, round int) (bool, error) {
	if slices.ContainsFunc(deck.Blocks, func(b domain.Block) bool { return domain.IsBlockDecided(b.Status) }) {
		return true, nil
	}
	sends, err := s.DeckFeedbackSends(ctx, actor, threadID, deck.ID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(sends, func(sent domain.DeckSend) bool { return sent.Round == 0 || sent.Round >= round }), nil
}

// WarnDeckEnd notifies the deck owner then each live block author, once per
// agent, that the human finished the deck, with the open remark count and, for
// decide decks, the decision tally. For a multi-thread attached deck (!deck.IsOrigin), authors absent
// from threadID are notified in deck.OriginThreadID. It returns the names of
// the notified agents.
func (s *Service) WarnDeckEnd(ctx context.Context, actor domain.Actor, threadID, deckID int64, filed *domain.Deck, audience domain.FeedbackAudience) ([]string, error) {
	if s.stores.Decks == nil || s.stores.Breadcrumbs == nil {
		return nil, nil
	}
	deck, err := s.stores.Decks.GetDeck(ctx, threadID, deckID, false)
	if err != nil {
		return nil, err
	}
	current, draft := deck.Round, deck.State == string(domain.DeckStateDraft)
	answered, err := s.stores.Decks.AnsweredDecks(ctx, []int64{deck.ID})
	if err != nil {
		return nil, err
	}
	if filed == nil {
		onScreen, err := s.DeckOnScreen(ctx, actor, threadID, deck, nil)
		if err != nil {
			return nil, err
		}
		filed = &onScreen
	}
	deck = *filed
	deck.Blocks = slices.DeleteFunc(slices.Clone(deck.Blocks), func(b domain.Block) bool { return b.ArchivedAt != nil })
	sent, _ := domain.DeckReviewClose(deck.State, deck.Round)
	if sent < current && !draft {
		if answered[deck.ID], err = s.answeredBefore(ctx, actor, threadID, deck, sent); err != nil {
			return nil, err
		}
	}
	earlier := 0
	if deck.Earlier != nil {
		earlier = len(deck.Earlier.Choices)
	}
	note := domain.DeckFiledNote(threadID, sent, current, draft, earlier)
	tally := domain.DeckDoneTally(deck)
	line := func(who, subject string, at int64) string {
		if deck.Nature == "decide" && !answered[deck.ID] {
			return domain.LineDeckFiledUnanswered(who, deck.ID, deck.Title, at, subject, domain.OpenChoices(deck.Blocks), note)
		}
		return domain.LineDeckDone(who, deck.ID, deck.Title, at, subject, tally, note)
	}
	var warned []string
	for _, rcp := range domain.ToWarnOfEnd(deck.OwnerAgent, deck.CreatedSession, audience.Concerned(deck.Blocks)) {
		name, werr := s.WarnAgent(ctx, actor, threadID, rcp.AgentID, rcp.SessionID, func(who, subject string) string {
			return line(who, subject, threadID)
		})
		if (werr != nil || name == "") && !deck.IsOrigin && deck.OriginThreadID > 0 && deck.OriginThreadID != threadID {
			name, werr = s.WarnAgent(ctx, actor, deck.OriginThreadID, rcp.AgentID, rcp.SessionID, func(who, subject string) string {
				return line(who, subject, deck.OriginThreadID)
			})
		}
		if werr == nil && name != "" {
			warned = append(warned, name)
		}
	}
	return warned, nil
}

// WarnDeckFeedback notifies the deck owner then each live block author, once per
// agent, that the human sent feedback on the deck. An author who takes part in
// threadID receives the thread message and is skipped; an absent one is notified in
// the thread the deck comes from.
func (s *Service) WarnDeckFeedback(ctx context.Context, actor domain.Actor, threadID, deckID int64, audience domain.FeedbackAudience) ([]string, error) {
	if s.stores.Decks == nil || s.stores.Breadcrumbs == nil {
		return nil, nil
	}
	deck, err := s.stores.Decks.GetDeck(ctx, threadID, deckID, false)
	if err != nil {
		return nil, err
	}
	origin := threadID
	if !deck.IsOrigin && deck.OriginThreadID > 0 {
		origin = deck.OriginThreadID
	}
	var warned []string
	for _, rcp := range domain.ToWarnOfEnd(deck.OwnerAgent, deck.CreatedSession, audience.Concerned(deck.Blocks)) {
		lines, err := s.stores.Breadcrumbs.ListAgentThreadSessions(ctx, threadID, rcp.AgentID)
		if err == nil && len(lines) > 0 {
			continue
		}
		name, err := s.WarnAgent(ctx, actor, origin, rcp.AgentID, rcp.SessionID, func(who, subject string) string {
			return domain.LineDeckFeedback(who, deck.ID, origin, subject)
		})
		if err == nil && name != "" {
			warned = append(warned, name)
		}
	}
	return warned, nil
}
