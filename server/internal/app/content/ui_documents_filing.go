package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

type FileDocumentsInput struct {
	Actor domain.Actor
	Now   time.Time
	Decks []FilingDeck
	Named *int

	LookupActor        func(ctx context.Context, actor domain.Actor) (agentID int64, sessionID *int64, name string, err error)
	LoadThread         func(ctx context.Context, actor domain.Actor, threadID int64, requireOpen bool) (domain.ThreadSummary, error)
	BuildExitMessage   func(threadID int64, deck domain.Deck, whoName string, remarks []domain.BlockRemark) (string, domain.DocumentEvent, bool)
	PublishMessage     func(ctx context.Context, threadID, messageID int64)
	WakeHibernated     func(ctx context.Context, threadID int64)
	WakeHibernatedLine func(ctx context.Context, threadID, sessionID int64)
}

type filingExit struct {
	thread   domain.ThreadSummary
	deck     domain.Deck
	remarks  []domain.BlockRemark
	silent   bool
	unsaid   bool
	audience domain.FeedbackAudience
}

type filingAuthor struct {
	agentID int64
	name    string
}

// FileDocuments also returns the agents woken; a failed read files nothing (#2907).
func (s *Service) FileDocuments(ctx context.Context, input FileDocumentsInput) (FileUIDocumentsResult, []string, error) {
	author, exits, err := s.filingExits(ctx, input)
	if err != nil {
		return FileUIDocumentsResult{}, nil, err
	}
	items := make([]UIFileDocumentItem, 0, len(input.Decks))
	for _, candidate := range input.Decks {
		item, err := filingItem(candidate, exits, author, input)
		if err != nil {
			return FileUIDocumentsResult{}, nil, err
		}
		items = append(items, item)
	}
	res, err := s.FileUIDocuments(ctx, FileUIDocumentsInput{UserID: input.Actor.UserID, Now: input.Now, Items: items})
	if err != nil {
		return FileUIDocumentsResult{}, nil, err
	}
	return res, s.tellFiledDecks(ctx, input, res.Notifications, exits), nil
}

func nothingToRead(err error) bool {
	return errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrForbidden) || errors.Is(err, domain.ErrConflict)
}

func (s *Service) filingExits(ctx context.Context, input FileDocumentsInput) (filingAuthor, map[int64]filingExit, error) {
	exits := make(map[int64]filingExit)
	var eligible []FilingDeck
	for _, candidate := range input.Decks {
		if !candidate.AlreadyFiled && candidate.asksHuman() {
			eligible = append(eligible, candidate)
		}
	}
	if len(eligible) == 0 || input.LookupActor == nil || input.LoadThread == nil {
		return filingAuthor{}, exits, nil
	}
	agentID, _, name, err := input.LookupActor(ctx, input.Actor)
	if err != nil {
		return filingAuthor{}, nil, fmt.Errorf("look up filing actor: %w", err)
	}
	humanIDs := s.LoadOperatorHumanAgentIDs(ctx, input.Actor.UserID, agentID)
	for _, candidate := range eligible {
		exit, found, err := s.filingExit(ctx, input, candidate, agentID, humanIDs)
		if err != nil {
			return filingAuthor{}, nil, err
		}
		if found {
			exits[candidate.DeckID] = exit
		}
	}
	return filingAuthor{agentID: agentID, name: name}, exits, nil
}

func (s *Service) filingExit(ctx context.Context, input FileDocumentsInput, candidate FilingDeck, agentID int64, humanIDs []int64) (filingExit, bool, error) {
	thread, err := input.LoadThread(ctx, input.Actor, candidate.ThreadID, true)
	if err != nil {
		if nothingToRead(err) {
			return filingExit{}, false, nil
		}
		return filingExit{}, false, fmt.Errorf("load thread %d to file deck %d: %w", candidate.ThreadID, candidate.DeckID, err)
	}
	deck, err := s.GetDeck(ctx, input.Actor, candidate.ThreadID, candidate.DeckID, false)
	if err != nil {
		if nothingToRead(err) {
			return filingExit{}, false, nil
		}
		return filingExit{}, false, fmt.Errorf("load deck %d to file it: %w", candidate.DeckID, err)
	}
	deck, err = s.DeckOnScreen(ctx, input.Actor, candidate.ThreadID, deck, input.Named)
	if err != nil {
		return filingExit{}, false, err
	}
	remarks, tells, err := s.DeckExit(ctx, input.Actor, &deck, candidate.ThreadID, humanIDs)
	if err != nil {
		return filingExit{}, false, err
	}
	out := filingExit{
		thread:  thread,
		deck:    deck,
		remarks: remarks,
		silent:  !tells,
		unsaid:  tells && len(remarks) == 0 && len(deck.Corrections) == 0 && (deck.Earlier == nil || len(deck.Earlier.Choices) == 0),
	}
	if !out.silent && !out.unsaid {
		if out.audience, err = s.feedbackAudience(ctx, input.Actor, candidate.ThreadID, agentID, deck, remarks); err != nil {
			return filingExit{}, false, err
		}
	}
	return out, true, nil
}

func filingItem(candidate FilingDeck, exits map[int64]filingExit, author filingAuthor, input FileDocumentsInput) (UIFileDocumentItem, error) {
	item := UIFileDocumentItem{
		DeckID:          candidate.DeckID,
		ThreadID:        candidate.ThreadID,
		AlreadyFiled:    candidate.AlreadyFiled,
		NotifyImmediate: candidate.asksHuman(),
		Version:         domain.ReaderRound(candidate.State, candidate.Round, input.Named),
	}
	if item.AlreadyFiled {
		return item, nil
	}
	exit, found := exits[candidate.DeckID]
	if !found || exit.silent || exit.unsaid {
		item.RecordNotification = item.NotifyImmediate && (!found || !exit.silent)
		return item, nil
	}
	item.RecordNotification = true
	if input.BuildExitMessage == nil {
		return item, nil
	}
	content, event, emit := input.BuildExitMessage(exit.thread.ID, exit.deck, author.name, exit.remarks)
	if !emit {
		return item, nil
	}
	event.Recipients = exit.audience.Recipients
	_, raw, err := domain.EncodeEventFields(event)
	if err != nil {
		return item, fmt.Errorf("encode review exit event: %w", err)
	}
	item.SystemMessage = &UIDeckSystemMessage{
		Thread:        exit.thread,
		CausedByAgent: author.agentID,
		Content:       content,
		EventData:     raw,
		EarlierOnly:   event.EarlierOnly,
	}
	return item, nil
}

func (s *Service) tellFiledDecks(ctx context.Context, input FileDocumentsInput, notifications []UIFileDocumentNotification, exits map[int64]filingExit) []string {
	woken := make([]string, 0)
	for _, n := range notifications {
		var audience domain.FeedbackAudience
		var filed *domain.Deck
		if exit, ok := exits[n.DeckID]; ok {
			filed, audience = &exit.deck, exit.audience
		}
		if n.MsgID > 0 {
			if input.PublishMessage != nil {
				input.PublishMessage(ctx, n.ThreadID, n.MsgID)
			}
			// Only a posted exit message wakes a hibernated session: a silent filing lets it sleep.
			wakeFeedbackAudience(ctx, n.ThreadID, audience, input.WakeHibernated, input.WakeHibernatedLine)
		}
		if names, err := s.WarnDeckEnd(ctx, input.Actor, n.ThreadID, n.DeckID, filed, audience); err == nil {
			woken = append(woken, names...)
		}
	}
	return woken
}
