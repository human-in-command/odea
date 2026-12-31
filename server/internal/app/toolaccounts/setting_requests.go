package toolaccounts

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

func (s *Service) SetSubscriptionSettings(settings toolaccountsports.SubscriptionSettings) {
	s.stores.Settings = settings
}

func (s *Service) AskSettingChange(ctx context.Context, actor domain.Actor, ask toolaccountsports.SettingProposal) (toolaccountsports.SubscriptionRequest, bool, error) {
	var none toolaccountsports.SubscriptionRequest
	if refusal := domain.CheckEntrustmentAsker(actor); refusal != nil {
		return none, false, refusal
	}
	if refusal := domain.CheckSettingProposal(ask.Setting, ask.Why); refusal != nil {
		return none, false, refusal
	}
	takesPart, err := s.stores.Requesters.SessionInThread(ctx, actor.UserID, ask.ThreadID, actor.SessionID)
	if err != nil {
		return none, false, err
	}
	if !takesPart {
		return none, false, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Name a thread this session takes part in.")
	}
	current, asked, err := s.stores.Settings.CheckSubscriptionSetting(ctx, actor.UserID, ask.AccountID, ask.Setting, ask.Value)
	if err != nil {
		return none, false, err
	}
	if refusal := domain.CheckSettingChanges(current, asked); refusal != nil {
		return none, false, refusal
	}
	why, err := json.Marshal(map[string]string{"why": strings.TrimSpace(ask.Why)})
	if err != nil {
		return none, false, fmt.Errorf("marshal why of a setting request: %w", err)
	}
	now := s.clock.Now().UTC()
	var request toolaccountsports.SubscriptionRequest
	var created bool
	var line entrustmentLine
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		request, created, txErr = s.stores.Requests.RecordRequest(txCtx, domain.SubscriptionRequest{
			OwnerUserID: actor.UserID, ToolAccountID: ask.AccountID,
			Change: ask.Setting, ValueBefore: current, ValueAsked: asked,
			RequesterSessionID: &actor.SessionID, ThreadID: &ask.ThreadID,
			CreatedAt: now, ExpiresAt: now.Add(domain.CredentialEntrustmentAnswerTTL),
		})
		if txErr != nil || !created {
			return txErr
		}
		line, txErr = s.sayProposal(txCtx, &request, why, now)
		return txErr
	})
	if err != nil {
		return none, false, err
	}
	if !created && (request.Change != ask.Setting || request.ValueAsked != asked) {
		return none, false, domain.OpenSubscriptionRequestRefusal(request.SubscriptionRequest)
	}
	s.publishEntrustmentLine(ctx, line, now)
	return request, created, nil
}

func (s *Service) sayProposal(ctx context.Context, request *toolaccountsports.SubscriptionRequest, why []byte, now time.Time) (entrustmentLine, error) {
	text := domain.EntrustmentLine(request.SubscriptionRequest, request.Label, request.Machine)
	messageID, err := s.stores.ThreadLines.PostThreadSystemMessage(ctx, *request.ThreadID, text, "", why, now)
	if err != nil || messageID <= 0 {
		return entrustmentLine{}, err
	}
	request.MessageID = &messageID
	return entrustmentLine{threadID: *request.ThreadID, messageID: messageID}, s.stores.Requests.SaveRequest(ctx, request.SubscriptionRequest)
}

func (s *Service) approveSetting(ctx context.Context, actor domain.Actor, locked toolaccountsports.SubscriptionRequest, now time.Time) (toolaccountsports.SubscriptionRequest, entrustmentLine, *domain.Refusal, error) {
	var none entrustmentLine
	current, _, err := s.stores.Settings.CheckSubscriptionSetting(ctx, actor.UserID, locked.ToolAccountID, locked.Change, locked.ValueAsked)
	if err != nil {
		return locked, none, nil, err
	}
	var outdated *domain.Refusal
	locked.ClosedAt, locked.AnsweredBy = &now, &actor.UserID
	if current != locked.ValueBefore {
		outdated = domain.Conflict(apiv3.CodeInvalidAccount,
			"This setting changed since the request.", "Nothing changed. Reload For You.")
		locked.State, locked.Failure = apiv3.CredentialEntrustmentFailed, apiv3.CredentialEntrustmentSubscriptionChanged
	} else {
		if err := s.stores.Settings.ApplySubscriptionSetting(ctx, actor, locked.ToolAccountID, locked.Change, locked.ValueAsked); err != nil {
			return locked, none, nil, err
		}
		locked.State = apiv3.CredentialEntrustmentDone
	}
	line, err := s.moveEntrustment(ctx, locked, now)
	return locked, line, outdated, err
}

func (s *Service) resumeDeliveries(ctx context.Context, request toolaccountsports.SubscriptionRequest) {
	if request.Change != apiv3.SubscriptionSettingMode {
		return
	}
	machines, err := s.stores.ManagedCredentials.ListMachinesLastSeen(ctx, request.OwnerUserID)
	if err != nil {
		s.warnWake(ctx, err)
		return
	}
	for _, machine := range machines {
		s.publishMachineWake(ctx, machine.ID, domain.LiveDeliveryResumed{})
	}
}

func (s *Service) warnWake(ctx context.Context, err error) {
	if s.logger != nil {
		s.logger.WarnContext(ctx, "machines not woken after a subscription setting", slog.String("error", err.Error()))
	}
}
