package toolaccounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

type entrustmentLine struct {
	threadID  int64
	messageID int64
}

type entrustable struct {
	account  domain.ToolAccount
	machine  domain.MachineLastSeen
	identity string
	stops    []string
}

func (s *Service) AskKeyEntrustment(ctx context.Context, actor domain.Actor, accountID int64, machineName string, threadID int64) (toolaccountsports.SubscriptionRequest, bool, error) {
	var none toolaccountsports.SubscriptionRequest
	if refusal := domain.CheckEntrustmentAsker(actor); refusal != nil {
		return none, false, refusal
	}
	takesPart, err := s.stores.Requesters.SessionInThread(ctx, actor.UserID, threadID, actor.SessionID)
	if err != nil {
		return none, false, err
	}
	if !takesPart {
		return none, false, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Name a thread this session takes part in.")
	}
	found, err := s.entrustableKey(ctx, actor.UserID, accountID, machineName)
	if err != nil {
		return none, false, err
	}
	now := s.clock.Now().UTC()
	var request toolaccountsports.SubscriptionRequest
	var created bool
	var line entrustmentLine
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		request, created, txErr = s.stores.Requests.RecordRequest(txCtx, domain.SubscriptionRequest{
			OwnerUserID: actor.UserID, ToolAccountID: accountID, MachineID: found.machine.ID,
			AccountKey: found.identity, StopsTools: found.stops,
			RequesterSessionID: &actor.SessionID, ThreadID: &threadID,
			CreatedAt: now, ExpiresAt: now.Add(domain.CredentialEntrustmentAnswerTTL),
		})
		if txErr != nil || !created {
			return txErr
		}
		line, txErr = s.sayEntrustment(txCtx, request, now)
		return txErr
	})
	if err != nil {
		return none, false, err
	}
	if !created && !request.AsksKey() {
		return none, false, domain.OpenSubscriptionRequestRefusal(request.SubscriptionRequest)
	}
	if !created && request.MachineID != found.machine.ID {
		return none, false, openEntrustmentRefusal(request.Machine)
	}
	s.publishEntrustmentLine(ctx, line, now)
	return request, created, nil
}

func openEntrustmentRefusal(machine string) *domain.Refusal {
	return domain.Conflict(apiv3.CodeAlreadyResolved,
		fmt.Sprintf("A request for this subscription is already open, for machine %q.", machine),
		"Wait for its answer, or ask the owner to refuse it in For You.")
}

func (s *Service) EntrustKeyFromScreen(ctx context.Context, actor domain.Actor, accountID int64, machineName string, confirm bool) (toolaccountsports.SubscriptionRequest, error) {
	var none toolaccountsports.SubscriptionRequest
	if refusal := domain.CheckEntrustmentAnswerer(actor); refusal != nil {
		return none, refusal
	}
	found, err := s.entrustableKey(ctx, actor.UserID, accountID, machineName)
	if err != nil {
		return none, err
	}
	if !confirm {
		return none, confirmEntrustmentRefusal(found)
	}
	now := s.clock.Now().UTC()
	var request toolaccountsports.SubscriptionRequest
	var line entrustmentLine
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var created bool
		var txErr error
		request, created, txErr = s.stores.Requests.RecordRequest(txCtx, domain.SubscriptionRequest{
			OwnerUserID: actor.UserID, ToolAccountID: accountID, MachineID: found.machine.ID,
			AccountKey: found.identity, StopsTools: found.stops,
			CreatedAt: now, ExpiresAt: now.Add(domain.CredentialEntrustmentAnswerTTL),
		})
		if txErr != nil {
			return txErr
		}
		if !created && !request.AsksKey() {
			return domain.OpenSubscriptionRequestRefusal(request.SubscriptionRequest)
		}
		if !created && request.MachineID != found.machine.ID {
			return openEntrustmentRefusal(request.Machine)
		}
		if request.State != apiv3.CredentialEntrustmentPending {
			return domain.Conflict(apiv3.CodeAlreadyResolved,
				"This key is already on its way.", "Wait for the machine to send it.")
		}
		request.StopsTools = found.stops
		request, line, txErr = s.approveEntrustment(txCtx, actor, request, found, now)
		return txErr
	})
	if err != nil {
		return none, err
	}
	s.announceEntrustmentAction(ctx, request, line, now)
	return request, nil
}

func confirmEntrustmentRefusal(found entrustable) *domain.Refusal {
	why := fmt.Sprintf("The key of %q found on %q will serve on all your machines, and Odea keeps it from then on.",
		found.account.Label, found.machine.Name)
	if len(found.stops) > 0 {
		why += " These tools would stop using this subscription: " + strings.Join(found.stops, ", ") + "."
	}
	return domain.Conflict(apiv3.CodeConfirmationRequired, why, "Confirm to entrust the key (confirm=true).")
}

func (s *Service) ApproveSubscriptionRequest(ctx context.Context, actor domain.Actor, requestID int64) (toolaccountsports.SubscriptionRequest, error) {
	var none toolaccountsports.SubscriptionRequest
	if refusal := domain.CheckEntrustmentAnswerer(actor); refusal != nil {
		return none, refusal
	}
	now := s.clock.Now().UTC()
	var request toolaccountsports.SubscriptionRequest
	var line entrustmentLine
	var outdated *domain.Refusal
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		locked, txErr := s.lockPendingEntrustment(txCtx, actor, requestID, now)
		if txErr != nil {
			return txErr
		}
		if locked.AsksKey() {
			request, line, outdated, txErr = s.approveKey(txCtx, actor, locked, now)
		} else {
			request, line, outdated, txErr = s.approveSetting(txCtx, actor, locked, now)
		}
		return txErr
	})
	if err != nil {
		return none, err
	}
	if outdated != nil {
		s.publishEntrustmentLine(ctx, line, now)
		return none, outdated
	}
	if request.AsksKey() {
		s.announceEntrustmentAction(ctx, request, line, now)
		return request, nil
	}
	s.publishEntrustmentLine(ctx, line, now)
	s.resumeDeliveries(ctx, request)
	return request, nil
}

func (s *Service) approveKey(ctx context.Context, actor domain.Actor, locked toolaccountsports.SubscriptionRequest, now time.Time) (toolaccountsports.SubscriptionRequest, entrustmentLine, *domain.Refusal, error) {
	var none entrustmentLine
	found, err := s.entrustableKey(ctx, actor.UserID, locked.ToolAccountID, locked.Machine)
	if err != nil {
		return locked, none, nil, err
	}
	if found.identity != locked.AccountKey {
		return locked, none, nil, domain.Conflict(apiv3.CodeInvalidAccount,
			"The key on this machine changed since the request.", "Refuse this request, then ask again.")
	}
	if outdated := domain.CheckEntrustmentStops(locked.StopsTools, found.stops); outdated != nil {
		locked.StopsTools = found.stops
		return locked, none, outdated, s.stores.Requests.SaveRequest(ctx, locked.SubscriptionRequest)
	}
	request, line, err := s.approveEntrustment(ctx, actor, locked, found, now)
	return request, line, nil, err
}

func (s *Service) RefuseSubscriptionRequest(ctx context.Context, actor domain.Actor, requestID int64) (toolaccountsports.SubscriptionRequest, error) {
	var none toolaccountsports.SubscriptionRequest
	if refusal := domain.CheckEntrustmentAnswerer(actor); refusal != nil {
		return none, refusal
	}
	now := s.clock.Now().UTC()
	var request toolaccountsports.SubscriptionRequest
	var line entrustmentLine
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		locked, txErr := s.lockPendingEntrustment(txCtx, actor, requestID, now)
		if txErr != nil {
			return txErr
		}
		locked.State, locked.ClosedAt, locked.AnsweredBy = apiv3.CredentialEntrustmentRefused, &now, &actor.UserID
		request = locked
		line, txErr = s.moveEntrustment(txCtx, locked, now)
		return txErr
	})
	if err != nil {
		return none, err
	}
	s.publishEntrustmentLine(ctx, line, now)
	return request, nil
}

func (s *Service) lockPendingEntrustment(ctx context.Context, actor domain.Actor, requestID int64, now time.Time) (toolaccountsports.SubscriptionRequest, error) {
	locked, err := s.stores.Requests.LockRequest(ctx, actor.UserID, requestID)
	if errors.Is(err, domain.ErrNotFound) {
		return locked, domain.NotFound(apiv3.CodeNotFound, "Request not found.", "Reload For You.")
	}
	if err != nil {
		return locked, err
	}
	if refusal := domain.CheckEntrustmentAnswer(locked.SubscriptionRequest, now); refusal != nil {
		return locked, refusal
	}
	return locked, nil
}

func (s *Service) approveEntrustment(ctx context.Context, actor domain.Actor, request toolaccountsports.SubscriptionRequest, found entrustable, now time.Time) (toolaccountsports.SubscriptionRequest, entrustmentLine, error) {
	var none entrustmentLine
	if refusal := domain.CheckCredentialKeyLasts(s.contentKeyState); refusal != nil {
		return request, none, refusal
	}
	if refusal := domain.CheckEntrustmentMachineOnline(found.machine, now); refusal != nil {
		return request, none, refusal
	}
	params, err := json.Marshal(apiv3.CredentialEntrustParameters{
		AccountKey: request.AccountKey, MachineID: request.MachineID,
		Provider: found.account.Provider, ToolAccountID: request.ToolAccountID,
	})
	if err != nil {
		return request, none, fmt.Errorf("marshal key entrustment %d: %w", request.ID, err)
	}
	accountID := request.ToolAccountID
	action, err := s.stores.Launches.CreateAction(ctx, domain.Action{
		Type:                apiv3.ActionAccountCredentialEntrust,
		TargetToolAccountID: &accountID,
		RequesterKind:       domain.RequesterKindOperator,
		RequesterHandle:     "Odea",
		Depth:               1,
		State:               domain.ActionStateRequested,
		Parameters:          params,
		RequestedAt:         now,
	})
	if err != nil {
		return request, none, err
	}
	request.State, request.ActionID, request.AnsweredBy = apiv3.CredentialEntrustmentApproved, &action.ID, &actor.UserID
	request.ExpiresAt = now.Add(domain.CredentialEntrustmentArrivalTTL)
	line, err := s.moveEntrustment(ctx, request, now)
	return request, line, err
}

func (s *Service) announceEntrustmentAction(ctx context.Context, request toolaccountsports.SubscriptionRequest, line entrustmentLine, now time.Time) {
	if request.ActionID != nil {
		s.publishMachineWake(ctx, request.MachineID, domain.LiveActionRequested{
			ActionID: *request.ActionID, MachineID: request.MachineID, Type: apiv3.ActionAccountCredentialEntrust,
		})
	}
	s.publishEntrustmentLine(ctx, line, now)
}

func (s *Service) moveEntrustment(ctx context.Context, request toolaccountsports.SubscriptionRequest, now time.Time) (entrustmentLine, error) {
	if err := s.stores.Requests.SaveRequest(ctx, request.SubscriptionRequest); err != nil {
		return entrustmentLine{}, err
	}
	return s.sayEntrustment(ctx, request, now)
}

func (s *Service) sayEntrustment(ctx context.Context, request toolaccountsports.SubscriptionRequest, now time.Time) (entrustmentLine, error) {
	text := domain.EntrustmentLine(request.SubscriptionRequest, request.Label, request.Machine)
	answered := request.State != apiv3.CredentialEntrustmentPending && request.State != apiv3.CredentialEntrustmentApproved
	if answered && request.RequesterSessionID != nil {
		if err := s.stores.Requesters.NotifyRequester(ctx, *request.RequesterSessionID, text, now); err != nil {
			return entrustmentLine{}, err
		}
	}
	return s.postEntrustmentText(ctx, request, text, now)
}

func (s *Service) postEntrustmentText(ctx context.Context, request toolaccountsports.SubscriptionRequest, text string, now time.Time) (entrustmentLine, error) {
	if request.ThreadID == nil {
		return entrustmentLine{}, nil
	}
	messageID, err := s.stores.ThreadLines.PostThreadSystemMessage(ctx, *request.ThreadID, text, "", nil, now)
	return entrustmentLine{threadID: *request.ThreadID, messageID: messageID}, err
}

func (s *Service) publishEntrustmentLine(ctx context.Context, line entrustmentLine, now time.Time) {
	if s.bus == nil || line.messageID <= 0 {
		return
	}
	channel := fmt.Sprintf("thread_%d", line.threadID)
	event, err := ports.NewEvent(domain.LiveMessageCreated{ThreadID: line.threadID, MessageID: line.messageID}, channel, now)
	if err != nil {
		return
	}
	if err := s.bus.Publish(ctx, channel, event); err != nil && s.logger != nil {
		s.logger.WarnContext(ctx, "key entrustment line not published", slog.String("error", err.Error()))
	}
}

func (s *Service) entrustableKey(ctx context.Context, ownerUserID, accountID int64, machineName string) (entrustable, error) {
	var none entrustable
	account, err := s.ownedAccount(ctx, ownerUserID, accountID)
	if err != nil {
		return none, err
	}
	seen, err := s.stores.ManagedCredentials.ListMachinesLastSeen(ctx, ownerUserID)
	if err != nil {
		return none, err
	}
	var machine domain.MachineLastSeen
	ids := make([]int64, 0, len(seen))
	for _, candidate := range seen {
		ids = append(ids, candidate.ID)
		if strings.EqualFold(candidate.Name, strings.TrimSpace(machineName)) {
			machine = candidate
		}
	}
	if machine.ID == 0 {
		return none, domain.NotFound(apiv3.CodeNotFound, "Machine not found among yours.", "Name one of your machines: odea machines.")
	}
	choices, err := s.stores.InventoryChoices.ListInventoryChoicesByMachines(ctx, ids)
	if err != nil {
		return none, err
	}
	installations, err := s.stores.Installations.ListInstallationsByOwner(ctx, ownerUserID)
	if err != nil {
		return none, err
	}
	machines := make([]domain.MachineSnapshot, 0, len(seen))
	for _, candidate := range seen {
		snapshot := domain.MachineSnapshot{ID: candidate.ID, Name: candidate.Name, Choices: choices[candidate.ID]}
		for _, installation := range installations {
			if installation.MachineID == candidate.ID {
				snapshot.Installations = append(snapshot.Installations, installation)
			}
		}
		machines = append(machines, snapshot)
	}
	identity, stops, refusal := domain.CheckKeyEntrustable(account, ownerUserID, machine, machines)
	if refusal != nil {
		return none, refusal
	}
	return entrustable{account: domain.WithSubscriptionAccess(account), machine: machine, identity: identity, stops: stops}, nil
}

func (s *Service) ReceiveEntrustedKey(ctx context.Context, actor domain.Actor, actionID int64, key domain.APIKey) error {
	if refusal := domain.CheckCredentialKeyLasts(s.contentKeyState); refusal != nil {
		return refusal
	}
	now := s.clock.Now().UTC()
	var request toolaccountsports.SubscriptionRequest
	var line entrustmentLine
	var rejected error
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		locked, txErr := s.stores.Requests.LockRequestByAction(txCtx, actionID)
		if errors.Is(txErr, domain.ErrNotFound) {
			return domain.NotFound(apiv3.CodeNotFound, "No key is expected for this action.", "Nothing was stored.")
		}
		if txErr != nil {
			return txErr
		}
		action, txErr := s.stores.Actions.GetActionByID(txCtx, actionID)
		if txErr != nil {
			return txErr
		}
		if refusal := domain.CheckEntrustedKeyArrival(locked.SubscriptionRequest, action, actor, now); refusal != nil {
			return refusal
		}
		request = locked
		failure, refusal, txErr := s.checkArrivedKey(txCtx, locked, key)
		if txErr != nil {
			return txErr
		}
		if refusal != nil {
			rejected = refusal
			request.State, request.Failure, request.ClosedAt = apiv3.CredentialEntrustmentFailed, failure, &now
		} else {
			if txErr = s.storeEntrustedKey(txCtx, request, key, now); txErr != nil {
				return txErr
			}
			request.State, request.ClosedAt = apiv3.CredentialEntrustmentDone, &now
		}
		line, txErr = s.moveEntrustment(txCtx, request, now)
		return txErr
	})
	if err != nil {
		return err
	}
	s.publishEntrustmentLine(ctx, line, now)
	if rejected != nil {
		return rejected
	}
	s.RequestCredentialProbe(ctx, request.OwnerUserID, request.ToolAccountID)
	return nil
}

func (s *Service) checkArrivedKey(ctx context.Context, request toolaccountsports.SubscriptionRequest, key domain.APIKey) (apiv3.CredentialEntrustmentFailure, *domain.Refusal, error) {
	found, err := s.entrustableKey(ctx, request.OwnerUserID, request.ToolAccountID, request.Machine)
	var changed *domain.Refusal
	if errors.As(err, &changed) {
		return apiv3.CredentialEntrustmentSubscriptionChanged, changed, nil
	}
	if err != nil {
		return "", nil, err
	}
	if found.identity != request.AccountKey {
		return apiv3.CredentialEntrustmentSubscriptionChanged, domain.Conflict(apiv3.CodeInvalidAccount,
			"The key declared for this subscription changed.", "Nothing was stored. Ask again."), nil
	}
	if refusal := domain.CheckEntrustedKeyIdentity(found.account.Provider, request.AccountKey, key); refusal != nil {
		return apiv3.CredentialEntrustmentFingerprintMismatch, refusal, nil
	}
	return "", nil, nil
}

func (s *Service) storeEntrustedKey(ctx context.Context, request toolaccountsports.SubscriptionRequest, key domain.APIKey, now time.Time) error {
	if s.secretKeys == nil {
		return domain.CheckCredentialKeyLasts("")
	}
	_, err := s.stores.CredentialVault.StoreToolAccountCredential(ctx, request.ToolAccountID, domain.ToolAccountCredentialWrite{
		OwnerUserID: request.OwnerUserID,
		DecidedAt:   now,
		Seal: func(account domain.ToolAccount) (domain.SealedToolAccountCredential, error) {
			return domain.SealToolAccountCredential(*s.secretKeys, request.OwnerUserID, account.ID, key)
		},
	})
	return err
}

func (s *Service) SettleKeyEntrustResult(ctx context.Context, action domain.Action, state string, payload ActionResultPayload) (string, ActionResultPayload, []byte, error) {
	kept := ActionResultPayload{}
	var reason apiv3.CredentialEntrustmentFailure
	if raw, ok := payload["reason_code"]; ok {
		_ = json.Unmarshal(raw, &reason)
	}
	request, err := s.stores.Requests.LockRequestByAction(ctx, action.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return "", nil, nil, err
	}
	switch {
	case request.State == apiv3.CredentialEntrustmentDone:
		state = domain.ActionStateDone
	case state == domain.ActionStateDone:
		state = domain.ActionStateFailed
		reason = apiv3.CredentialEntrustmentConnectorFailed
	}
	if state != domain.ActionStateDone {
		if !reason.Valid() {
			reason = apiv3.CredentialEntrustmentConnectorFailed
		}
		encoded, err := json.Marshal(reason)
		if err != nil {
			return "", nil, nil, fmt.Errorf("marshal reason of action %d: %w", action.ID, err)
		}
		kept["reason_code"] = encoded
	}
	raw, err := json.Marshal(kept)
	if err != nil {
		return "", nil, nil, fmt.Errorf("marshal result of action %d: %w", action.ID, err)
	}
	return state, kept, raw, nil
}

func (s *Service) ApplyKeyEntrustInTx(txCtx context.Context, updated domain.Action, payload ActionResultPayload) (threadID, messageID int64, err error) {
	if updated.Type != apiv3.ActionAccountCredentialEntrust || updated.State == domain.ActionStateDone {
		return 0, 0, nil
	}
	request, err := s.stores.Requests.LockRequestByAction(txCtx, updated.ID)
	if errors.Is(err, domain.ErrNotFound) || err == nil && request.State != apiv3.CredentialEntrustmentApproved {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	now := s.clock.Now().UTC()
	var reason apiv3.CredentialEntrustmentFailure
	_ = json.Unmarshal(payload["reason_code"], &reason)
	request.State, request.Failure, request.ClosedAt = apiv3.CredentialEntrustmentFailed, reason, &now
	line, err := s.moveEntrustment(txCtx, request, now)
	return line.threadID, line.messageID, err
}

func (s *Service) sayProviderAnswer(ctx context.Context, accountID int64, state domain.CredentialState) error {
	if s.stores.Requests == nil {
		return nil
	}
	request, err := s.stores.Requests.RecordProviderAnswer(ctx, accountID, state)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	now := s.clock.Now().UTC()
	text := domain.EntrustmentProviderLine(request.Label, state)
	if request.RequesterSessionID != nil {
		if err := s.stores.Requesters.NotifyRequester(ctx, *request.RequesterSessionID, text, now); err != nil {
			return err
		}
	}
	_, err = s.postEntrustmentText(ctx, request, text, now)
	return err
}

func (s *Service) ExpireSubscriptionRequests(ctx context.Context, now time.Time) (int, error) {
	if s.stores.Requests == nil {
		return 0, nil
	}
	var lines []entrustmentLine
	var closed int
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		expired, err := s.stores.Requests.ExpireRequests(txCtx, now)
		if err != nil {
			return err
		}
		closed = len(expired)
		for _, request := range expired {
			line, err := s.sayEntrustment(txCtx, request, now)
			if err != nil {
				return err
			}
			lines = append(lines, line)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, line := range lines {
		s.publishEntrustmentLine(ctx, line, now)
	}
	return closed, nil
}
