package content

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type AnsweredSecretApproval struct {
	Approval  domain.SecretApproval
	MessageID int64
}

func (s *Service) holdSecretForApproval(ctx context.Context, rec domain.SecretRecord, env domain.SecretEnvelope, approval domain.SecretApproval) (EntrustSecretResult, error) {
	stored, err := s.stores.SecretApprovals.RecordSecretApproval(ctx, rec, env, approval)
	if err != nil {
		return EntrustSecretResult{}, err
	}
	return EntrustSecretResult{
		Record:             stored,
		OwnerUserID:        approval.OwnerUserID,
		AwaitingApproval:   true,
		RecipientSessionID: approval.RecipientSessionID,
	}, nil
}

func (s *Service) ApproveSecretShare(ctx context.Context, actor domain.Actor, secretID int64) (AnsweredSecretApproval, error) {
	return s.answerSecretApproval(ctx, actor, secretID, domain.SecretShareApprovalApproved, s.releaseApprovedSecret)
}

func (s *Service) RefuseSecretShare(ctx context.Context, actor domain.Actor, secretID int64) (AnsweredSecretApproval, error) {
	return s.answerSecretApproval(ctx, actor, secretID, domain.SecretShareApprovalRefused,
		func(txCtx context.Context, approval domain.SecretApproval) (int64, error) {
			reason := domain.SecretApprovalEraseReason(domain.SecretShareApprovalRefused)
			return 0, s.stores.Secrets.EraseSecret(txCtx, approval.SecretID, reason, s.clock.Now().UTC())
		})
}

func (s *Service) releaseApprovedSecret(ctx context.Context, approval domain.SecretApproval) (int64, error) {
	recipient, err := s.stores.SecretShares.GetSecretShareParty(ctx, approval.ThreadID, approval.RecipientSessionID)
	if err != nil {
		return 0, err
	}
	if refusal := domain.CheckSecretApprovalRecipient(recipient); refusal != nil {
		return 0, refusal
	}
	thread, err := s.stores.Threads.GetThreadSummary(ctx, approval.ThreadID)
	if err != nil {
		return 0, err
	}
	if refusal := refuseReadOnlyThread(thread); refusal != nil {
		return 0, refusal
	}
	placeholder := domain.SecretSharedPlaceholder(approval.RecipientSessionID, approval.Note)
	messageID, err := s.stores.ThreadMessages.AppendThreadMessage(ctx, thread, domain.MessageKindMessage,
		&approval.SenderAgentID, &approval.SenderSessionID, nil, nil, placeholder, nil, nil, nil, s.clock.Now().UTC())
	if err != nil {
		return 0, err
	}
	return messageID, s.stores.SecretApprovals.ReleaseSecret(ctx, approval, messageID)
}

func (s *Service) answerSecretApproval(
	ctx context.Context,
	actor domain.Actor,
	secretID int64,
	answer domain.SecretShareApprovalState,
	apply func(context.Context, domain.SecretApproval) (int64, error),
) (AnsweredSecretApproval, error) {
	if refusal := domain.CheckSecretApprovalAnswerer(actor); refusal != nil {
		return AnsweredSecretApproval{}, refusal
	}
	var answered AnsweredSecretApproval
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		approval, err := s.stores.SecretApprovals.LockSecretApproval(txCtx, actor.UserID, secretID)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.NotFound(apiv3.CodeNotFound, "Secret approval not found.", "Reload For You.")
		}
		if err != nil {
			return err
		}
		now := s.clock.Now().UTC()
		if refusal := domain.CheckSecretApprovalAnswer(approval, now); refusal != nil {
			return refusal
		}
		messageID, err := apply(txCtx, approval)
		if err != nil {
			return err
		}
		if _, err := s.stores.SecretApprovals.CloseSecretApproval(txCtx, secretID, answer, &actor.UserID, now); err != nil {
			return err
		}
		approval.State = answer
		answered = AnsweredSecretApproval{Approval: approval, MessageID: messageID}
		if !approval.SenderOpen {
			return nil
		}
		return s.stores.SecretApprovals.NotifySecretSender(txCtx, approval, domain.SecretApprovalSenderLine(approval, answer), now)
	})
	if err != nil {
		return AnsweredSecretApproval{}, err
	}
	return answered, nil
}
