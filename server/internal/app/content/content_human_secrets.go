package content

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// Human secrets: one-time AES-256-GCM secrets revealed by the thread human.

// humanSecretTTL resolves the TTL of a human secret from its ttl_minutes or
// ttl_s input, both bounded to the 1..60 minutes window.
func humanSecretTTL(in EntrustSecretInput) (time.Duration, int, *domain.Refusal) {
	switch {
	case in.TTLMinutes != 0:
		if in.TTLMinutes < domain.HumanSecretMinTTLMinutes || in.TTLMinutes > domain.HumanSecretMaxTTLMinutes {
			return 0, 0, domain.InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("Secret TTL must be between %d and %d minutes.", domain.HumanSecretMinTTLMinutes, domain.HumanSecretMaxTTLMinutes),
				"Use a ttl_minutes value between 1 and 60.",
				apiv3.FieldProblem{Name: "ttl_minutes", Problem: "must be between 1 and 60"},
			)
		}
		return time.Duration(in.TTLMinutes) * time.Minute, in.TTLMinutes, nil
	case in.TTLSeconds != 0:
		minS := domain.HumanSecretMinTTLMinutes * 60
		maxS := domain.HumanSecretMaxTTLMinutes * 60
		if in.TTLSeconds < minS || in.TTLSeconds > maxS {
			return 0, 0, domain.InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("Secret TTL must be between %d and %d seconds.", minS, maxS),
				"Use a TTL between 1 and 60 minutes.",
				apiv3.FieldProblem{Name: "ttl_s", Problem: fmt.Sprintf("must be between %d and %d", minS, maxS)},
			)
		}
		ttl := time.Duration(in.TTLSeconds) * time.Second
		return ttl, (in.TTLSeconds + 59) / 60, nil
	default:
		ttlMin := domain.HumanSecretDefaultTTLMinutes
		return time.Duration(ttlMin) * time.Minute, ttlMin, nil
	}
}

// humanSecretEntrustThread loads the thread and checks that the session actor
// may entrust a secret for its human there.
func (s *Service) humanSecretEntrustThread(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadSummary, error) {
	thread, err := s.stores.Threads.GetThreadSummary(ctx, threadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
		}
		return domain.ThreadSummary{}, err
	}
	ok, err := s.stores.Threads.IsThreadParticipant(ctx, threadID, actor.AgentID)
	if err != nil {
		return domain.ThreadSummary{}, err
	}
	if !ok {
		return domain.ThreadSummary{}, domain.Forbidden(
			apiv3.CodeNotParticipant,
			"You do not participate in this thread.",
			"Join or be invited to the thread before entrusting a secret.",
		)
	}
	if thread.State == "closed" {
		return domain.ThreadSummary{}, domain.Conflict(apiv3.CodeThreadClosed, "Thread is closed.", "Reopen the thread first.")
	}
	if thread.State == "archived" {
		return domain.ThreadSummary{}, domain.Conflict(apiv3.CodeThreadArchived, "Thread is archived.", "Archived threads are read-only.")
	}
	return thread, nil
}

// humanSecretLabel resolves the label of a human secret from label or note.
func humanSecretLabel(in EntrustSecretInput) (string, *domain.Refusal) {
	label := strings.TrimSpace(in.Label)
	if label == "" {
		label = strings.TrimSpace(in.Note)
	}
	if len(label) == 0 || len(label) > domain.HumanSecretLabelMaxLen {
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Secret label must be between 1 and %d characters.", domain.HumanSecretLabelMaxLen),
			"Provide a concise non-empty label for the secret.",
			apiv3.FieldProblem{Name: "label", Problem: fmt.Sprintf("must be 1..%d characters", domain.HumanSecretLabelMaxLen)},
		)
	}
	return label, nil
}

// checkHumanSecretValue checks the size of a human secret value.
func checkHumanSecretValue(secret string) *domain.Refusal {
	if len(secret) == 0 {
		return domain.InvalidInput(
			apiv3.CodeEmptySecret,
			"Secret value cannot be empty.",
			"Provide a non-empty secret value via standard input or --file.",
			apiv3.FieldProblem{Name: "value", Problem: "must not be empty"},
		)
	}
	if len(secret) > domain.HumanSecretValueMaxBytes {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Secret value exceeds %d bytes.", domain.HumanSecretValueMaxBytes),
			"Reduce the secret payload to at most 64 KiB.",
			apiv3.FieldProblem{Name: "value", Problem: fmt.Sprintf("must be at most %d bytes", domain.HumanSecretValueMaxBytes)},
		)
	}
	return nil
}

func (s *Service) entrustSecretForHuman(ctx context.Context, actor domain.Actor, threadID int64, in EntrustSecretInput) (EntrustSecretResult, error) {
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 || actor.AgentID <= 0 {
		return EntrustSecretResult{}, domain.Forbidden(
			apiv3.CodeSessionRequired,
			"An active participating agent session is required to entrust a secret for the human.",
			"Authenticate with X-Odea-Token and X-Odea-Session.",
		)
	}
	thread, err := s.humanSecretEntrustThread(ctx, actor, threadID)
	if err != nil {
		return EntrustSecretResult{}, err
	}
	label, lref := humanSecretLabel(in)
	if lref != nil {
		return EntrustSecretResult{}, lref
	}
	if vref := checkHumanSecretValue(in.Secret); vref != nil {
		return EntrustSecretResult{}, vref
	}

	ttl, ttlMin, ref := humanSecretTTL(in)
	if ref != nil {
		return EntrustSecretResult{}, ref
	}

	aad := domain.SecretAAD(threadID)
	env, err := domain.SealSecret(s.secretKeys, aad, []byte(in.Secret))
	if err != nil {
		return EntrustSecretResult{}, err
	}

	authorHandle := actor.Handle()
	if authorHandle == "" {
		authorHandle = actor.AgentName
	}
	now := s.clock.Now().UTC()
	expiresAt := now.Add(ttl)
	noteCopy := label
	agentID := actor.AgentID
	sessionID := actor.SessionID

	var res EntrustSecretResult
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		content := fmt.Sprintf("%s entrusted an encrypted secret for the human: %q (expires in %d min)", authorHandle, label, ttlMin)
		// The line is written first because the secret record points at it; its
		// event data takes the record's ID in the same transaction, just below.
		secretEvent := domain.SecretForHumanEvent{
			Actor:       domain.AgentEventActor(authorHandle),
			ExpiresAt:   expiresAt.UTC().Format(time.RFC3339Nano),
			HasSecretID: true,
			Label:       label,
			TTLMinutes:  ttlMin,
		}
		event, pendingData, err := domain.EncodeEventFields(secretEvent)
		if err != nil {
			return err
		}
		msgID, err := s.stores.ThreadMessages.AppendThreadSystemMessage(txCtx, thread, &agentID, &sessionID, content, event, pendingData, now)
		if err != nil {
			return err
		}

		rec, err := s.stores.HumanSecrets.CreateHumanSecret(txCtx, domain.SecretRecord{
			MessageID:     msgID,
			ThreadID:      threadID,
			Note:          &noteCopy,
			EntrustedBy:   agentID,
			EntrustedAt:   now,
			ExpiresAt:     expiresAt,
			ForHuman:      true,
			AuthorAgent:   &agentID,
			AuthorSession: &sessionID,
		}, env)
		if err != nil {
			return err
		}

		secretEvent.SecretID = rec.ID
		_, rawEventData, err := domain.EncodeEventFields(secretEvent)
		if err != nil {
			return err
		}
		if err := s.stores.ThreadMessages.UpdateMessageEventData(txCtx, msgID, rawEventData); err != nil {
			return err
		}

		var ownerID int64
		if thread.OwnerUserID != nil {
			ownerID = *thread.OwnerUserID
		}
		res = EntrustSecretResult{
			Record:       rec,
			KeyID:        env.KeyID,
			Label:        label,
			TTLMinutes:   ttlMin,
			AuthorHandle: authorHandle,
			OwnerUserID:  ownerID,
		}
		return nil
	})
	if err != nil {
		return EntrustSecretResult{}, err
	}
	return res, nil
}

// ListHumanSecrets lists non-sensitive metadata for Agent-to-Human secrets in a thread.
func (s *Service) ListHumanSecrets(ctx context.Context, actor domain.Actor, threadID int64) ([]domain.HumanSecretMeta, error) {
	if _, err := s.requireHumanSecretOperator(ctx, actor, threadID); err != nil {
		return nil, err
	}
	return s.stores.HumanSecrets.ListHumanSecrets(ctx, threadID, s.clock.Now().UTC(), 50)
}

// RevealHumanSecret atomically decrypts an Agent-to-Human secret and wipes its
// ciphertext so it can only ever be revealed once.
func (s *Service) RevealHumanSecret(ctx context.Context, actor domain.Actor, threadID, secretID int64) (RevealHumanSecretResult, error) {
	thread, err := s.requireHumanSecretOperator(ctx, actor, threadID)
	if err != nil {
		return RevealHumanSecretResult{}, err
	}

	now := s.clock.Now().UTC()
	aad := domain.SecretAAD(threadID)
	var ownerID int64
	if thread.OwnerUserID != nil {
		ownerID = *thread.OwnerUserID
	}

	var (
		res        RevealHumanSecretResult
		expiredErr error
	)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		res, expiredErr, txErr = s.revealHumanSecretInTx(txCtx, actor, threadID, secretID, aad, ownerID, now)
		return txErr
	})
	if err != nil {
		return RevealHumanSecretResult{}, err
	}
	if expiredErr != nil {
		return RevealHumanSecretResult{}, expiredErr
	}
	return res, nil
}

// revealHumanSecretInTx runs the transactional part of a human secret reveal:
// state checks, expiry erasure, decryption and consumption. It also reports an
// expiry refusal through its second return (with a nil error so the erase
// commits).
func (s *Service) revealHumanSecretInTx(ctx context.Context, actor domain.Actor, threadID, secretID int64, aad []byte, ownerID int64, now time.Time) (RevealHumanSecretResult, error, error) {
	rec, env, err := s.stores.HumanSecrets.GetHumanSecretForUpdate(ctx, threadID, secretID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return RevealHumanSecretResult{}, nil, domain.NotFound(apiv3.CodeNotFound, "Secret not found.", "Verify the secret ID and thread ID.")
		}
		return RevealHumanSecretResult{}, nil, err
	}
	if rec.DestroyedAt != nil || rec.ConsumedAt != nil {
		return RevealHumanSecretResult{}, nil, domain.NewRefusal(
			410,
			apiv3.CodeSecretConsumed,
			"This secret has already been revealed or destroyed.",
			"Ask the agent to entrust a new secret if still needed.",
		)
	}
	if !rec.ExpiresAt.After(now) {
		if err := s.stores.Secrets.EraseSecret(ctx, rec.ID, "timeout", now); err != nil {
			return RevealHumanSecretResult{}, nil, err
		}
		expiredErr := domain.NewRefusal(
			410,
			apiv3.CodeSecretExpired,
			"This secret has expired and its encrypted payload was erased.",
			"Ask the agent to entrust a new secret.",
		)
		return RevealHumanSecretResult{}, expiredErr, nil
	}
	if rec.ErasedAt != nil || len(env.Ciphertext) == 0 {
		return RevealHumanSecretResult{}, nil, domain.NewRefusal(
			410,
			apiv3.CodeSecretConsumed,
			"This secret has already been erased.",
			"Ask the agent to entrust a new secret if still needed.",
		)
	}
	plain, err := domain.OpenSecret(s.secretKeys, aad, env)
	if err != nil {
		return RevealHumanSecretResult{}, nil, fmt.Errorf("decrypt human secret %d: %w", rec.ID, err)
	}
	if err := s.stores.HumanSecrets.ConsumeHumanSecret(ctx, rec.ID, actor.UserID, now); err != nil {
		return RevealHumanSecretResult{}, nil, err
	}
	label := ""
	if rec.Note != nil {
		label = *rec.Note
	}
	return RevealHumanSecretResult{
		ID:          rec.ID,
		ThreadID:    rec.ThreadID,
		Label:       label,
		Value:       string(plain),
		RevealedAt:  now,
		Consumed:    true,
		OwnerUserID: ownerID,
	}, nil, nil
}

// DestroyHumanSecret atomically wipes the ciphertext and marks an Agent-to-Human
// secret as destroyed (idempotent if already destroyed or consumed).
func (s *Service) DestroyHumanSecret(ctx context.Context, actor domain.Actor, threadID, secretID int64) (DestroyHumanSecretResult, error) {
	thread, err := s.requireHumanSecretOperator(ctx, actor, threadID)
	if err != nil {
		return DestroyHumanSecretResult{}, err
	}
	now := s.clock.Now().UTC()
	var ownerID int64
	if thread.OwnerUserID != nil {
		ownerID = *thread.OwnerUserID
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		rec, _, err := s.stores.HumanSecrets.GetHumanSecretForUpdate(txCtx, threadID, secretID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(apiv3.CodeNotFound, "Secret not found.", "Verify the secret ID and thread ID.")
			}
			return err
		}
		return s.stores.HumanSecrets.DestroyHumanSecret(txCtx, rec.ID, actor.UserID, now)
	})
	if err != nil {
		return DestroyHumanSecretResult{}, err
	}
	return DestroyHumanSecretResult{
		ID:          secretID,
		ThreadID:    threadID,
		Destroyed:   true,
		DestroyedAt: now,
		OwnerUserID: ownerID,
	}, nil
}

func (s *Service) requireHumanSecretOperator(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadSummary, error) {
	if actor.Kind != domain.ActorOperator || actor.UserID <= 0 {
		return domain.ThreadSummary{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Only an authorized human operator can access secrets entrusted for the human.",
			"Authenticate in the web interface as the thread owner or a team member.",
		)
	}
	thread, err := s.stores.Threads.GetThreadSummary(ctx, threadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
		}
		return domain.ThreadSummary{}, err
	}
	ok, err := s.stores.Threads.IsUserThreadMember(ctx, threadID, actor.UserID)
	if err != nil {
		return domain.ThreadSummary{}, err
	}
	if !ok {
		return domain.ThreadSummary{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"You do not have access to secrets in this thread.",
			"Only the thread owner or a team member can view or reveal these secrets.",
		)
	}
	return thread, nil
}
