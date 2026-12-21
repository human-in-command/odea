package messaging

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// AddReaction adds an emoji reaction from the caller to a thread message.
func (s *Service) AddReaction(ctx context.Context, actor domain.Actor, in ReactionInput) (ReactionResult, error) {
	return s.mutateReaction(ctx, actor, in, true)
}

// RemoveReaction removes an emoji reaction placed by the caller on a thread message.
func (s *Service) RemoveReaction(ctx context.Context, actor domain.Actor, in ReactionInput) (ReactionResult, error) {
	return s.mutateReaction(ctx, actor, in, false)
}

func (s *Service) mutateReaction(ctx context.Context, actor domain.Actor, in ReactionInput, add bool) (ReactionResult, error) {
	if !actor.IsAuthenticated() {
		return ReactionResult{}, domain.ErrUnauthorized
	}
	emoji, ref := domain.ValidateEmoji(in.Emoji)
	if ref != nil {
		return ReactionResult{}, ref
	}
	now := s.clock.Now().UTC()
	thread, changed, groups, notifyMach, notifyUsers, err := s.mutateReactionInTx(ctx, actor, in, emoji, add, now)
	if err != nil {
		return ReactionResult{}, err
	}
	if changed {
		s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, "reaction_changed", map[string]any{
			"thread_id":  thread.ID,
			"message_id": in.MessageID,
			"emoji":      emoji,
			"set":        add,
		}, now)
	}
	return ReactionResult{
		ThreadID:  thread.ID,
		MessageID: in.MessageID,
		Emoji:     emoji,
		Set:       add,
		Changed:   changed,
		Groups:    groups,
	}, nil
}

// mutateReactionInTx applies or removes a reaction in one transaction.
func (s *Service) mutateReactionInTx(ctx context.Context, actor domain.Actor, in ReactionInput, emoji string, add bool, now time.Time) (domain.Thread, bool, []domain.ReactionGroup, []int64, []int64, error) {
	var (
		thread      domain.Thread
		changed     bool
		groups      []domain.ReactionGroup
		notifyMach  []int64
		notifyUsers []int64
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		th, msg, ident, err := s.loadReactionTarget(txCtx, actor, in, now)
		if err != nil {
			return err
		}
		isOwnMsg, err := checkOwnMessageReaction(actor, ident, msg, th)
		if err != nil {
			return err
		}
		changedValue, err := s.applyReactionMutation(txCtx, th, msg, ident, isOwnMsg, emoji, add, now)
		if err != nil {
			return err
		}
		changed = changedValue
		byMsg, err := s.stores.Reactions.ListReactionsByMessages(txCtx, []int64{msg.ID})
		if err != nil {
			return err
		}
		parts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
		if err != nil {
			return err
		}
		thread = th
		groups = domain.GroupReactions(byMsg[msg.ID], actor)
		notifyMach, notifyUsers = collectAudience(th, parts)
		return nil
	})
	if err != nil {
		return domain.Thread{}, false, nil, nil, nil, err
	}
	return thread, changed, groups, notifyMach, notifyUsers, nil
}

// loadReactionTarget loads the authorized thread, message and caller identity.
func (s *Service) loadReactionTarget(txCtx context.Context, actor domain.Actor, in ReactionInput, now time.Time) (domain.Thread, domain.Message, resolvedActorIdentity, error) {
	th, _, err := s.loadAuthorizedThread(txCtx, actor, in.ThreadID, true)
	if err != nil {
		return domain.Thread{}, domain.Message{}, resolvedActorIdentity{}, err
	}
	msg, err := s.stores.MessageReads.GetMessage(txCtx, in.MessageID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Thread{}, domain.Message{}, resolvedActorIdentity{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Message %d was not found.", in.MessageID),
				"Verify the message ID and retry.",
			)
		}
		return domain.Thread{}, domain.Message{}, resolvedActorIdentity{}, err
	}
	if msg.ThreadID != th.ID {
		return domain.Thread{}, domain.Message{}, resolvedActorIdentity{}, domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Message %d does not belong to thread %d.", in.MessageID, th.ID),
			"Verify the thread and message IDs.",
		)
	}
	if msg.AuthorAgent == nil || msg.Kind == domain.MessageKindSystem {
		return domain.Thread{}, domain.Message{}, resolvedActorIdentity{}, domain.Conflict(
			apiv3.RefusalCode("system_line"),
			fmt.Sprintf("Message %d in thread %d is a system line: reactions only apply to authored messages.", msg.ID, th.ID),
			"React to an agent or human message.",
		)
	}
	if msg.DeletedAt != nil {
		return domain.Thread{}, domain.Message{}, resolvedActorIdentity{}, domain.Conflict(
			apiv3.CodeMessageErased,
			fmt.Sprintf("Message %d in thread %d is deleted.", msg.ID, th.ID),
			"React to another message.",
		)
	}
	ident, err := s.resolveActorIdentity(txCtx, actor, now)
	if err != nil {
		return domain.Thread{}, domain.Message{}, resolvedActorIdentity{}, err
	}
	return th, msg, ident, nil
}

// checkOwnMessageReaction refuses reactions on the caller's own message.
func checkOwnMessageReaction(actor domain.Actor, ident resolvedActorIdentity, msg domain.Message, th domain.Thread) (bool, error) {
	isOwnMsg := false
	if msg.AuthorSession != nil && ident.sessionID != nil {
		isOwnMsg = *msg.AuthorSession == *ident.sessionID
	} else if msg.AuthorSession == nil && msg.AuthorAgent != nil {
		isOwnMsg = *msg.AuthorAgent == ident.agentID
	}
	if actor.Kind == domain.ActorSession && ident.sessionID != nil && isOwnMsg {
		return isOwnMsg, domain.Conflict(
			apiv3.CodeOwnMessage,
			fmt.Sprintf("Message %d in thread %d is yours: reactions only apply to other participants' messages.", msg.ID, th.ID),
			"React to another participant's message.",
		)
	}
	return isOwnMsg, nil
}

// applyReactionMutation adds or removes the caller's reaction.
func (s *Service) applyReactionMutation(txCtx context.Context, th domain.Thread, msg domain.Message, ident resolvedActorIdentity, isOwnMsg bool, emoji string, add bool, now time.Time) (bool, error) {
	if add {
		_, wasAdded, err := s.stores.Reactions.AddReaction(txCtx, domain.Reaction{
			MessageID: msg.ID,
			ThreadID:  th.ID,
			UserID:    ident.userID,
			AgentID:   ident.agentID,
			SessionID: ident.sessionID,
			Emoji:     emoji,
			CreatedAt: now,
		})
		if err != nil {
			return false, err
		}
		if wasAdded && msg.AuthorAgent != nil && !isOwnMsg {
			if err := s.createReactionBreadcrumb(txCtx, th.ID, msg, ident.agentID, ident.handle, emoji, now); err != nil {
				return false, err
			}
		}
		return wasAdded, nil
	}
	removed, err := s.stores.Reactions.RemoveReaction(txCtx, msg.ID, ident.userID, ident.sessionID, emoji)
	if err != nil {
		return false, err
	}
	return removed, nil
}
