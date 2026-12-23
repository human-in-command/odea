package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

// Multi-thread deck attachment and detachment.

// --- Multi-thread document attachment (deck_threads) ---

// AttachDeckOptions controls optional attachment settings and pre-flight confirmations.
type AttachDeckOptions struct {
	AccessMode string
	Confirm    bool
	Audience   string
	// OpeningForOthers is set only by the creation of a thread opened for others,
	// which attaches its documents in its own transaction. The HTTP attach path
	// builds its options field by field, so a request cannot set it.
	OpeningForOthers bool
}

// AttachDeckResult summarizes a deck attachment into a target thread.
type AttachDeckResult struct {
	DeckID              int64
	Title               string
	OriginThreadID      int64
	TargetThreadID      int64
	AccessMode          string
	EffectiveAccessMode string
	Audience            string
	AlreadyAttached     bool
	MessageID           int64
}

// DetachDeckResult summarizes detaching a deck from an attached thread.
type DetachDeckResult struct {
	DeckID         int64
	Title          string
	OriginThreadID int64
	TargetThreadID int64
	MessageID      int64
}

func (s *Service) actorInThreadPolicyScope(ctx context.Context, actor domain.Actor, pol domain.ThreadDeckPolicy) (bool, error) {
	switch actor.Kind {
	case domain.ActorOperator:
		if actor.UserID <= 0 {
			return false, nil
		}
		return s.stores.Threads.IsUserThreadMember(ctx, pol.ID, actor.UserID)
	case domain.ActorSession:
		hasTeamScope := false
		if pol.Scope == domain.ThreadScopeTeam && pol.TeamID != nil && *pol.TeamID > 0 && actor.AgentID > 0 {
			var sidPtr *int64
			if actor.SessionID > 0 {
				sid := actor.SessionID
				sidPtr = &sid
			}
			ok, err := s.stores.Threads.HasSessionTeamThreadScope(ctx, pol.ID, *pol.TeamID, actor.AgentID, sidPtr)
			if err != nil {
				return false, err
			}
			hasTeamScope = ok
		}
		return domain.IsThreadInSessionScope(actor, domain.ThreadSummary{
			ID:          pol.ID,
			Scope:       pol.Scope,
			OwnerUserID: pol.OwnerUserID,
			TeamID:      pol.TeamID,
		}, hasTeamScope), nil
	default:
		return false, nil
	}
}

// AttachDeck attaches a live document (accepting decks.id or legacy
// documents.id) to targetThreadID inside a single transaction.
func (s *Service) AttachDeck(ctx context.Context, actor domain.Actor, targetThreadID, rawDocID int64, opts AttachDeckOptions) (AttachDeckResult, error) {
	var res AttachDeckResult
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		res, txErr = s.AttachDeckInTx(txCtx, actor, targetThreadID, rawDocID, opts)
		return txErr
	})
	if err != nil {
		return AttachDeckResult{}, err
	}
	return res, nil
}

// AttachDeckInTx validates and records a deck_threads attachment inside an
// existing transaction (used by AttachDeck, CreateThread, and LaunchSession).
func (s *Service) AttachDeckInTx(txCtx context.Context, actor domain.Actor, targetThreadID, rawDocID int64, opts AttachDeckOptions) (AttachDeckResult, error) {
	accessMode, ref := domain.NormalizeDeckAccessMode(opts.AccessMode)
	if ref != nil {
		return AttachDeckResult{}, ref
	}
	requestedAudience, ref := domain.NormalizeAttachAudience(opts.Audience)
	if ref != nil {
		return AttachDeckResult{}, ref
	}
	now := s.clock.Now().UTC()

	if err := checkAttachDeckActor(actor); err != nil {
		return AttachDeckResult{}, err
	}

	targetPol, err := s.attachTargetPolicy(txCtx, actor, targetThreadID, now)
	if err != nil {
		return AttachDeckResult{}, err
	}
	inTargetScope := true // attachTargetPolicy refuses out-of-scope targets
	deckID, info, err := s.attachDeckPolicy(txCtx, rawDocID, now)
	if err != nil {
		return AttachDeckResult{}, err
	}
	inOriginScope, err := s.actorInThreadPolicyScope(txCtx, actor, info.OriginThread)
	if err != nil {
		return AttachDeckResult{}, err
	}
	inOrigin, inAnyAttached, inTarget, isOriginCreator, err := s.attachDeckSessionFlags(txCtx, actor, targetThreadID, info)
	// The opening right holds only for the agent that created the target thread, in the
	// transaction that opens it: a flag from any other caller is ignored.
	openingForOthers := opts.OpeningForOthers && actor.Kind == domain.ActorSession && actor.AgentID > 0 && targetPol.CreatedBy == actor.AgentID
	if err != nil {
		return AttachDeckResult{}, err
	}

	if ref := domain.CanAttachDeck(domain.AttachDeckInput{
		Actor:                      actor,
		OriginThread:               info.OriginThread,
		TargetThread:               targetPol,
		DeckArchived:               info.ArchivedAt != nil,
		DeckAudience:               info.Audience,
		ConfirmAgentsInHumanThread: opts.Confirm,
		PromoteAudience:            requestedAudience,
		ActorInOriginScope:         inOriginScope,
		ActorInTargetScope:         inTargetScope,
		OpeningForOthers:           openingForOthers,
		ActorInOrigin:              inOrigin,
		ActorInAnyAttached:         inAnyAttached,
		ActorInTarget:              inTarget,
		ActorIsOriginCreator:       isOriginCreator,
	}); ref != nil {
		return AttachDeckResult{}, ref
	}

	effectiveAudience := info.Audience
	if effectiveAudience == "" {
		effectiveAudience = "human"
	}
	if requestedAudience == "human" && effectiveAudience != "human" {
		if _, err := s.stores.DeckThreadWrites.UpdateDeckAudience(txCtx, deckID, "human"); err != nil {
			return AttachDeckResult{}, err
		}
		effectiveAudience = "human"
	}

	actorAgentID, actorSessionID, whoName, par, err := s.attachDeckActorIDs(txCtx, actor, now)
	if err != nil {
		return AttachDeckResult{}, err
	}

	effectiveMode := domain.EffectiveDeckAccessMode(false, accessMode, info.OriginThread.HasActiveGateway)
	inserted, err := s.stores.DeckThreadWrites.AttachDeckToThread(txCtx, domain.DeckThreadLink{
		DeckID:            deckID,
		ThreadID:          targetThreadID,
		IsOrigin:          false,
		AccessMode:        accessMode,
		AttachedAt:        now,
		AttachedByAgent:   actorAgentID,
		AttachedBySession: actorSessionID,
	})
	if err != nil {
		return AttachDeckResult{}, err
	}

	msgID, err := s.announceDeckAttachment(txCtx, targetThreadID, deckID, info, accessMode, effectiveMode, actorAgentID, actorSessionID, whoName, par, now, inserted)
	if err != nil {
		return AttachDeckResult{}, err
	}
	if !inserted {
		if existing, gErr := s.stores.DeckThreadLinks.GetDeckThreadLink(txCtx, deckID, targetThreadID); gErr == nil {
			accessMode = existing.AccessMode
			effectiveMode = domain.EffectiveDeckAccessMode(existing.IsOrigin, existing.AccessMode, info.OriginThread.HasActiveGateway)
		}
	}

	return AttachDeckResult{
		DeckID:              deckID,
		Title:               info.Title,
		OriginThreadID:      info.OriginThread.ID,
		TargetThreadID:      targetThreadID,
		AccessMode:          accessMode,
		EffectiveAccessMode: effectiveMode,
		Audience:            effectiveAudience,
		AlreadyAttached:     !inserted,
		MessageID:           msgID,
	}, nil
}

// attachTargetPolicy loads the target thread's deck policy, refusing unknown or
// out-of-scope targets uniformly as a missing thread.
func (s *Service) attachTargetPolicy(ctx context.Context, actor domain.Actor, targetThreadID int64, now time.Time) (domain.ThreadDeckPolicy, error) {
	targetPol, err := s.stores.DeckThreadPolicies.GetThreadDeckPolicy(ctx, targetThreadID, now)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ThreadDeckPolicy{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the target thread ID.")
		}
		return domain.ThreadDeckPolicy{}, err
	}
	inTargetScope, err := s.actorInThreadPolicyScope(ctx, actor, targetPol)
	if err != nil {
		return domain.ThreadDeckPolicy{}, err
	}
	if !inTargetScope {
		return domain.ThreadDeckPolicy{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the target thread ID.")
	}
	return targetPol, nil
}

// attachDeckPolicy resolves the deck and its policy info.
func (s *Service) attachDeckPolicy(ctx context.Context, rawDocID int64, now time.Time) (int64, contentports.DeckPolicyInfo, error) {
	deckID, err := s.stores.DeckThreadPolicies.ResolveDeckID(ctx, rawDocID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, contentports.DeckPolicyInfo{}, domain.NotFound(apiv3.CodeNotFound, "Document not found.", "Verify the document ID.")
		}
		return 0, contentports.DeckPolicyInfo{}, err
	}
	info, err := s.stores.DeckThreadPolicies.GetDeckPolicyInfo(ctx, deckID, now)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, contentports.DeckPolicyInfo{}, domain.NotFound(apiv3.CodeNotFound, "Document not found.", "Verify the document ID.")
		}
		return 0, contentports.DeckPolicyInfo{}, err
	}
	return deckID, info, nil
}

// checkAttachDeckActor refuses unauthenticated, gateway and unknown-kind actors.
func checkAttachDeckActor(actor domain.Actor) error {
	if !actor.IsAuthenticated() {
		return domain.Unauthorized(apiv3.CodeMissingToken, "Authentication is required to attach a document.", "Authenticate as a participating session or operator.")
	}
	if actor.Kind == domain.ActorGateway {
		return domain.Forbidden(apiv3.CodeAccessDenied, "External guests cannot attach documents to other threads.", "Ask an internal participant or the thread owner.")
	}
	if actor.Kind != domain.ActorOperator && actor.Kind != domain.ActorSession {
		return domain.Forbidden(apiv3.CodeSessionRequired, "A participating session or operator credential is required.", "Provide X-Odea-Session or sign in as an operator.")
	}
	return nil
}

// attachDeckSessionFlags gathers a session actor's participation flags on the
// origin, target and attached threads of a deck.
func (s *Service) attachDeckSessionFlags(ctx context.Context, actor domain.Actor, targetThreadID int64, info contentports.DeckPolicyInfo) (bool, bool, bool, bool, error) {
	var inOrigin, inAnyAttached, inTarget, isOriginCreator bool
	if actor.Kind != domain.ActorSession || actor.AgentID <= 0 {
		return inOrigin, inAnyAttached, inTarget, isOriginCreator, nil
	}
	var err error
	if inTarget, err = s.stores.Threads.IsThreadParticipant(ctx, targetThreadID, actor.AgentID); err != nil {
		return false, false, false, false, err
	}
	if inOrigin, err = s.stores.Threads.IsThreadParticipant(ctx, info.OriginThread.ID, actor.AgentID); err != nil {
		return false, false, false, false, err
	}
	if inAnyAttached, err = s.stores.Threads.IsAgentParticipantInAnyThread(ctx, actor.AgentID, info.AttachedThreadIDs); err != nil {
		return false, false, false, false, err
	}
	isOriginCreator = info.OriginThread.CreatedBy == actor.AgentID
	return inOrigin, inAnyAttached, inTarget, isOriginCreator, nil
}

// attachDeckActorIDs resolves the acting agent/session ids and display name.
func (s *Service) attachDeckActorIDs(ctx context.Context, actor domain.Actor, now time.Time) (*int64, *int64, string, string, error) {
	var (
		actorAgentID   *int64
		actorSessionID *int64
		whoName        = actor.Handle()
		par            = "agent"
	)
	if actor.Kind == domain.ActorOperator {
		par = "human"
		if actor.UserLogin != "" {
			whoName = actor.UserLogin
		}
		aid, err := s.stores.ThreadAgents.EnsureHumanAgent(ctx, actor.UserID, actor.UserLogin, now)
		if err != nil {
			return nil, nil, "", "", err
		}
		actorAgentID = &aid
		return actorAgentID, actorSessionID, whoName, par, nil
	}
	if actor.Kind == domain.ActorSession && actor.AgentID > 0 {
		aid := actor.AgentID
		actorAgentID = &aid
		if actor.SessionID > 0 {
			sid := actor.SessionID
			actorSessionID = &sid
		}
	}
	return actorAgentID, actorSessionID, whoName, par, nil
}

// announceDeckAttachment records the system line of a fresh attachment and
// returns its message id (0 when the deck was already attached).
func (s *Service) announceDeckAttachment(ctx context.Context, targetThreadID, deckID int64, info contentports.DeckPolicyInfo, accessMode, effectiveMode string, actorAgentID, actorSessionID *int64, whoName, par string, now time.Time, inserted bool) (int64, error) {
	if !inserted {
		return 0, nil
	}
	targetSummary, err := s.stores.Threads.GetThreadSummary(ctx, targetThreadID)
	if err != nil {
		return 0, err
	}
	attachEvent := domain.DocumentEvent{
		AccessMode:          accessMode,
		Action:              domain.DocumentActionAttach,
		Actor:               domain.NamedEventActor(par, whoName),
		Deck:                true,
		DocumentID:          deckID,
		EffectiveAccessMode: effectiveMode,
		OriginThreadID:      info.OriginThread.ID,
		ThreadID:            targetThreadID,
		Title:               info.Title,
	}
	content := fmt.Sprintf("%s attached document #%d %q (origin: thread #%d)", whoName, deckID, info.Title, info.OriginThread.ID)
	if effectiveMode == domain.DeckAccessModeRead {
		content += " [read-only]"
	}
	event, rawEventData, err := domain.EncodeEventFields(attachEvent)
	if err != nil {
		return 0, err
	}
	return s.stores.ThreadMessages.AppendThreadSystemMessage(
		ctx, targetSummary, actorAgentID, actorSessionID, content, event, rawEventData, now,
	)
}

// detachDeckSessionFlags gathers a session actor's participation flags for a
// detachment decision.
func (s *Service) detachDeckSessionFlags(ctx context.Context, actor domain.Actor, targetThreadID, originThreadID, originCreator int64) (bool, bool, bool, error) {
	var inOrigin, inTarget, isOriginCreator bool
	if actor.Kind != domain.ActorSession || actor.AgentID <= 0 {
		return inOrigin, inTarget, isOriginCreator, nil
	}
	var err error
	if inTarget, err = s.stores.Threads.IsThreadParticipant(ctx, targetThreadID, actor.AgentID); err != nil {
		return false, false, false, err
	}
	if inOrigin, err = s.stores.Threads.IsThreadParticipant(ctx, originThreadID, actor.AgentID); err != nil {
		return false, false, false, err
	}
	isOriginCreator = originCreator == actor.AgentID
	return inOrigin, inTarget, isOriginCreator, nil
}

// announceDeckDetachment records the system line of a detachment.
func (s *Service) announceDeckDetachment(ctx context.Context, actor domain.Actor, targetThreadID, deckID int64, info contentports.DeckPolicyInfo, now time.Time) (int64, error) {
	actorAgentID, actorSessionID, whoName, par, err := s.attachDeckActorIDs(ctx, actor, now)
	if err != nil {
		return 0, err
	}
	targetSummary, err := s.stores.Threads.GetThreadSummary(ctx, targetThreadID)
	if err != nil {
		return 0, err
	}
	detachEvent := domain.DocumentEvent{
		Action:         domain.DocumentActionDetach,
		Actor:          domain.NamedEventActor(par, whoName),
		Deck:           true,
		DocumentID:     deckID,
		OriginThreadID: info.OriginThread.ID,
		ThreadID:       targetThreadID,
		Title:          info.Title,
	}
	content := fmt.Sprintf("%s detached document #%d %q from this thread", whoName, deckID, info.Title)
	event, rawEventData, err := domain.EncodeEventFields(detachEvent)
	if err != nil {
		return 0, err
	}
	return s.stores.ThreadMessages.AppendThreadSystemMessage(
		ctx, targetSummary, actorAgentID, actorSessionID, content, event, rawEventData, now,
	)
}

// DetachDeck detaches a document from targetThreadID. The origin thread can
// never be detached (archive instead).
func (s *Service) DetachDeck(ctx context.Context, actor domain.Actor, targetThreadID, rawDocID int64) (DetachDeckResult, error) {
	now := s.clock.Now().UTC()
	var res DetachDeckResult
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		res, txErr = s.detachDeckInTx(txCtx, actor, targetThreadID, rawDocID, now)
		return txErr
	})
	if err != nil {
		return DetachDeckResult{}, err
	}
	return res, nil
}

// detachDeckInTx runs the transactional part of a detachment: policy load,
// permission decision, removal and the system announcement.
func (s *Service) detachDeckInTx(ctx context.Context, actor domain.Actor, targetThreadID, rawDocID int64, now time.Time) (DetachDeckResult, error) {
	targetPol, err := s.stores.DeckThreadPolicies.GetThreadDeckPolicy(ctx, targetThreadID, now)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return DetachDeckResult{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
		}
		return DetachDeckResult{}, err
	}
	deckID, err := s.resolveDeckIDForThread(ctx, targetThreadID, rawDocID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return DetachDeckResult{}, s.refuseNotAttached(ctx, actor, targetPol)
		}
		return DetachDeckResult{}, err
	}
	info, err := s.stores.DeckThreadPolicies.GetDeckPolicyInfo(ctx, deckID, now)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return DetachDeckResult{}, domain.NotFound(apiv3.CodeNotFound, "Document not found.", "Verify the document ID.")
		}
		return DetachDeckResult{}, err
	}
	inTargetScope, err := s.actorInThreadPolicyScope(ctx, actor, targetPol)
	if err != nil {
		return DetachDeckResult{}, err
	}
	inOriginScope, err := s.actorInThreadPolicyScope(ctx, actor, info.OriginThread)
	if err != nil {
		return DetachDeckResult{}, err
	}
	link, err := s.stores.DeckThreadLinks.GetDeckThreadLink(ctx, deckID, targetThreadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return DetachDeckResult{}, s.refuseNotAttached(ctx, actor, targetPol)
		}
		return DetachDeckResult{}, err
	}
	inOrigin, inTarget, isOriginCreator, err := s.detachDeckSessionFlags(ctx, actor, targetThreadID, info.OriginThread.ID, info.OriginThread.CreatedBy)
	if err != nil {
		return DetachDeckResult{}, err
	}
	if ref := domain.CanDetachDeck(domain.DetachDeckInput{
		Actor:                actor,
		OriginThread:         info.OriginThread,
		TargetThread:         targetPol,
		TargetIsOrigin:       link.IsOrigin,
		ActorInOriginScope:   inOriginScope,
		ActorInTargetScope:   inTargetScope,
		ActorInOrigin:        inOrigin,
		ActorInTarget:        inTarget,
		ActorIsOriginCreator: isOriginCreator,
	}); ref != nil {
		return DetachDeckResult{}, ref
	}
	removed, err := s.stores.DeckThreadWrites.DetachDeckFromThread(ctx, deckID, targetThreadID)
	if err != nil {
		return DetachDeckResult{}, err
	}
	if !removed {
		return DetachDeckResult{}, domain.NotFound(apiv3.CodeNotFound, "Document is not attached to this thread.", "Verify the thread and document IDs.")
	}
	msgID, err := s.announceDeckDetachment(ctx, actor, targetThreadID, deckID, info, now)
	if err != nil {
		return DetachDeckResult{}, err
	}
	return DetachDeckResult{
		DeckID:         deckID,
		Title:          info.Title,
		OriginThreadID: info.OriginThread.ID,
		TargetThreadID: targetThreadID,
		MessageID:      msgID,
	}, nil
}

// refuseNotAttached answers a detach of a document the target thread does not
// carry, once what the actor reaches of that thread is known.
func (s *Service) refuseNotAttached(ctx context.Context, actor domain.Actor, target domain.ThreadDeckPolicy) error {
	inScope, err := s.actorInThreadPolicyScope(ctx, actor, target)
	if err != nil {
		return err
	}
	inTarget := false
	if actor.Kind == domain.ActorSession && actor.AgentID > 0 {
		if inTarget, err = s.stores.Threads.IsThreadParticipant(ctx, target.ID, actor.AgentID); err != nil {
			return err
		}
	}
	return domain.RefuseNotAttached(actor, target, inScope, inTarget)
}
