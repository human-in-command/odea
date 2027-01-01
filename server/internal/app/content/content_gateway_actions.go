package content

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) proposeGatewayAction(ctx context.Context, actor domain.Actor, threadID, gwID int64, action string, durationHours int, includeHistory *bool) (CreateGatewayResult, error) {
	durH := int(gatewayDuration(durationHours) / time.Hour)
	now := s.clock.Now().UTC()
	var out domain.GatewayProposal
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		thread, err := s.requireThreadReadable(txCtx, actor, threadID)
		if err != nil {
			return err
		}
		if thread.State != "open" {
			return domain.Conflict(apiv3.CodeThreadClosed, "Cannot propose a gateway action on a closed thread.", "Reopen the thread first.")
		}
		if refusal := domain.RefuseOutsideInOwnerThread(thread.ReservedTo, domain.OwnerThreadEntrant{IsGuest: true}); refusal != nil && action == domain.GatewayProposalActionRearm {
			return refusal
		}
		gw, err := s.stores.GatewayRuntime.GetGatewayByID(txCtx, gwID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(apiv3.CodeNotFound, "Gateway not found.", "Verify the gateway ID.")
			}
			return err
		}
		if gw.ThreadID != threadID {
			return domain.NotFound(apiv3.CodeNotFound, "Gateway not found.", "Verify the gateway ID.")
		}
		if refusal := thread.CheckGuestCode(gw); refusal != nil && action == domain.GatewayProposalActionRearm {
			return refusal
		}
		if (action == domain.GatewayProposalActionExtend || action == domain.GatewayProposalActionRevoke) && gw.RevokedAt != nil {
			return domain.NotFound(apiv3.CodeNotFound, "Gateway not found or already revoked.", "Verify the gateway ID.")
		}
		incl := gw.IncludeHistory
		if action == domain.GatewayProposalActionRearm && includeHistory != nil {
			incl = *includeHistory
		}
		agentID, sessionID := actor.AgentID, actor.SessionID
		targetID := gw.ID
		out, err = s.stores.GatewayProposals.CreateGatewayProposal(txCtx, domain.GatewayProposal{
			ThreadID:         threadID,
			Action:           action,
			TargetGatewayID:  &targetID,
			Name:             gw.Name,
			DurationHours:    durH,
			IncludeHistory:   incl,
			Permissions:      gw.NormalizedPermissions(),
			RequesterAgentID: &agentID,
			RequesterSession: &sessionID,
			RequesterHandle:  actor.Handle(),
		}, now)
		if err != nil {
			return err
		}
		var content string
		switch action {
		case domain.GatewayProposalActionRearm:
			content = fmt.Sprintf("%s proposed rearming guest gateway %q (%dh), waiting for operator approval", actor.Handle(), gw.Name, durH)
		case domain.GatewayProposalActionExtend:
			content = fmt.Sprintf("%s proposed extending guest gateway %q (%dh), waiting for operator approval", actor.Handle(), gw.Name, durH)
		case domain.GatewayProposalActionRevoke:
			content = fmt.Sprintf("%s proposed revoking guest gateway %q, waiting for operator approval", actor.Handle(), gw.Name)
		default:
			content = fmt.Sprintf("%s proposed a guest gateway %q (%dh), waiting for operator approval", actor.Handle(), gw.Name, durH)
		}
		event, rawEventData, err := domain.EncodeEventFields(domain.GatewayProposalEvent{
			Action:          domain.GatewayProposalAction(action),
			DurationHours:   durH,
			Name:            gw.Name,
			ProposalID:      out.ID,
			Requester:       actor.Handle(),
			TargetGatewayID: targetID,
		})
		if err != nil {
			return err
		}
		_, err = s.stores.ThreadMessages.AppendThreadSystemMessage(txCtx, thread, &agentID, &sessionID, content, event, rawEventData, now)
		return err
	})
	if err != nil {
		return CreateGatewayResult{}, err
	}
	return CreateGatewayResult{Proposal: &out, Action: action}, nil
}

// An operator extends immediately; a participating agent session only files a proposal for
// operator approval.
func (s *Service) ExtendGateway(ctx context.Context, actor domain.Actor, threadID, gwID int64, durationHours int) (CreateGatewayResult, error) {
	if actor.Kind != domain.ActorOperator && !actor.CanAdmin() {
		if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
			return s.proposeGatewayAction(ctx, actor, threadID, gwID, "extend", durationHours, nil)
		}
		return CreateGatewayResult{}, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Only an operator can extend a guest gateway.",
			"Authenticate as an operator.",
		)
	}
	return s.applyExtendGateway(ctx, actor, threadID, gwID, durationHours)
}

func (s *Service) applyExtendGateway(ctx context.Context, actor domain.Actor, threadID, gwID int64, durationHours int) (CreateGatewayResult, error) {
	if _, err := s.requireThreadReadable(ctx, actor, threadID); err != nil {
		return CreateGatewayResult{}, err
	}
	dur := gatewayDuration(durationHours)
	now := s.clock.Now().UTC()
	gw, err := s.stores.GatewayManage.ExtendGateway(ctx, threadID, gwID, now.Add(dur))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return CreateGatewayResult{}, domain.NotFound(apiv3.CodeNotFound, "Gateway not found or already revoked.", "Verify the gateway ID.")
		}
		return CreateGatewayResult{}, err
	}
	return CreateGatewayResult{Gateway: gw, Action: "extend"}, nil
}

// A rearm invalidates any previous code or guest token but keeps agent_id and read_up_to. A
// participating agent session only files a proposal for operator approval.
func (s *Service) RearmGateway(ctx context.Context, actor domain.Actor, threadID, gwID int64, durationHours int, includeHistory *bool) (CreateGatewayResult, error) {
	if actor.Kind != domain.ActorOperator && !actor.CanAdmin() {
		if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
			return s.proposeGatewayAction(ctx, actor, threadID, gwID, "rearm", durationHours, includeHistory)
		}
		return CreateGatewayResult{}, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Only an operator can rearm a guest gateway.",
			"Authenticate as an operator.",
		)
	}
	rearmed, err := s.applyRearmGateway(ctx, actor, threadID, gwID, durationHours, includeHistory)
	return rearmed, shared.TraceStoppedGesture(ctx, s.gestures, err)
}

func (s *Service) applyRearmGateway(ctx context.Context, actor domain.Actor, threadID, gwID int64, durationHours int, includeHistory *bool) (CreateGatewayResult, error) {
	salt, err := shared.RandomHex(16)
	if err != nil {
		return CreateGatewayResult{}, err
	}
	formattedCode, ok := s.DeriveGatewayCode(salt)
	if !ok {
		rawCode, err := shared.RandomFromAlphabet(gatewayCodeAlphabet, 20)
		if err != nil {
			return CreateGatewayResult{}, err
		}
		formattedCode = "agp-" + strings.ToLower(rawCode)
	}
	var rearmed domain.GatewayRecord
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		rearmed, err = s.rearmGatewayInTx(txCtx, actor, threadID, gwID, rearmGatewayParams{
			salt: salt, codeHash: shared.SHA256Hex(formattedCode), dur: gatewayDuration(durationHours), includeHistory: includeHistory,
		})
		return err
	})
	if err != nil {
		return CreateGatewayResult{}, err
	}
	s.pendingCodesMu.Lock()
	s.pendingCodes[rearmed.ID] = formattedCode
	s.pendingCodesMu.Unlock()
	return CreateGatewayResult{
		Gateway: rearmed,
		Code:    formattedCode,
		Action:  "rearm",
	}, nil
}

type rearmGatewayParams struct {
	salt           string
	codeHash       string
	dur            time.Duration
	includeHistory *bool
}

func (s *Service) rearmGatewayInTx(ctx context.Context, actor domain.Actor, threadID, gwID int64, params rearmGatewayParams) (domain.GatewayRecord, error) {
	thread, err := s.requireThreadReadable(ctx, actor, threadID)
	if err != nil {
		return domain.GatewayRecord{}, err
	}
	if refusal := domain.RefuseOutsideInOwnerThread(thread.ReservedTo, domain.OwnerThreadEntrant{IsGuest: true}); refusal != nil {
		return domain.GatewayRecord{}, refusal
	}
	if err := s.checkGuestInvitedAfterLink(ctx, thread, gwID); err != nil {
		return domain.GatewayRecord{}, err
	}
	var sinceMsgID *int64
	if params.includeHistory != nil && !*params.includeHistory {
		sinceMsgID = thread.LastMessageID
	}
	now := s.clock.Now().UTC()
	rearmed, err := s.stores.GatewayManage.RearmGateway(ctx, threadID, gwID, params.salt, params.codeHash, now.Add(params.dur), params.includeHistory, sinceMsgID, actor.UserID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.GatewayRecord{}, domain.NotFound(apiv3.CodeNotFound, "Gateway not found.", "Verify the gateway ID.")
	}
	if err != nil {
		return domain.GatewayRecord{}, err
	}
	return rearmed, s.enterGuest(ctx, actor, threadID, rearmed.AgentID, now)
}

func (s *Service) checkGuestInvitedAfterLink(ctx context.Context, thread domain.ThreadSummary, gwID int64) error {
	if thread.OutsideStoppedAt == nil {
		return nil
	}
	guest, err := s.stores.GatewayRuntime.GetGatewayByID(ctx, gwID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && guest.ThreadID != thread.ID) {
		return domain.NotFound(apiv3.CodeNotFound, "Gateway not found.", "Verify the gateway ID.")
	}
	if err != nil {
		return err
	}
	if refusal := thread.CheckGuestCode(guest); refusal != nil {
		return refusal
	}
	return nil
}
