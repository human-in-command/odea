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

type CreateGatewayInput struct {
	Name           string
	DurationHours  int
	IncludeHistory *bool
	Permissions    string
}

type CreateGatewayResult struct {
	Gateway domain.GatewayRecord
	Code    string
	Action  string
	// Proposal is set instead of Gateway when an agent session asked and an
	// operator still has to approve.
	Proposal *domain.GatewayProposal
}

// An operator gets the gateway immediately. A participating agent session only files a proposal:
// no gateway row, code or access exists until an operator approves it.
func (s *Service) CreateGateway(ctx context.Context, actor domain.Actor, threadID int64, in CreateGatewayInput) (CreateGatewayResult, error) {
	if actor.Kind != domain.ActorOperator && !actor.CanAdmin() {
		if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
			return s.proposeGateway(ctx, actor, threadID, in)
		}
		return CreateGatewayResult{}, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Only an operator can create a guest gateway.",
			"Authenticate as an operator to issue a guest gateway.",
		)
	}
	issued, err := s.issueGateway(ctx, actor, threadID, in)
	return issued, shared.TraceStoppedGesture(ctx, s.gestures, err)
}

func gatewayDuration(hours int) time.Duration {
	dur := domain.GatewayDefaultDuration
	if hours > 0 {
		dur = time.Duration(hours) * time.Hour
	}
	if dur > domain.GatewayMaxDuration {
		dur = domain.GatewayMaxDuration
	}
	return dur
}

func (s *Service) proposeGateway(ctx context.Context, actor domain.Actor, threadID int64, in CreateGatewayInput) (CreateGatewayResult, error) {
	name, ref := domain.ValidateGatewayName(in.Name)
	if ref != nil {
		return CreateGatewayResult{}, ref
	}
	perms, ref := domain.ValidateGatewayPermissions(in.Permissions)
	if ref != nil {
		return CreateGatewayResult{}, ref
	}
	durH := int(gatewayDuration(in.DurationHours) / time.Hour)
	includeHistory := true
	if in.IncludeHistory != nil {
		includeHistory = *in.IncludeHistory
	}
	now := s.clock.Now().UTC()
	var out domain.GatewayProposal
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		thread, err := s.requireThreadReadable(txCtx, actor, threadID)
		if err != nil {
			return err
		}
		if thread.State != "open" {
			return domain.Conflict(apiv3.CodeThreadClosed, "Cannot propose a gateway on a closed thread.", "Reopen the thread first.")
		}
		if refusal := domain.RefuseOutsideInOwnerThread(thread.ReservedTo, domain.OwnerThreadEntrant{IsGuest: true}); refusal != nil {
			return refusal
		}
		agentID, sessionID := actor.AgentID, actor.SessionID
		out, err = s.stores.GatewayProposals.CreateGatewayProposal(txCtx, domain.GatewayProposal{
			ThreadID:         threadID,
			Action:           "create",
			Name:             name,
			DurationHours:    durH,
			IncludeHistory:   includeHistory,
			Permissions:      perms,
			RequesterAgentID: &agentID,
			RequesterSession: &sessionID,
			RequesterHandle:  actor.Handle(),
		}, now)
		if err != nil {
			return err
		}
		content := fmt.Sprintf("%s proposed a guest gateway %q (%dh), waiting for operator approval", actor.Handle(), name, durH)
		event, rawEventData, err := domain.EncodeEventFields(domain.GatewayProposalEvent{
			Action:        domain.GatewayProposalActionCreate,
			DurationHours: durH,
			Name:          name,
			Permissions:   domain.GatewayPermission(perms),
			ProposalID:    out.ID,
			Requester:     actor.Handle(),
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
	return CreateGatewayResult{Proposal: &out}, nil
}

// Any secret code is returned to the approving operator only and never posted.
func (s *Service) ApproveGatewayProposal(ctx context.Context, actor domain.Actor, proposalID int64) (CreateGatewayResult, error) {
	if actor.Kind != domain.ActorOperator && !actor.CanAdmin() {
		return CreateGatewayResult{}, domain.Forbidden(apiv3.CodeNotOperator, "Only an operator can approve a gateway proposal.", "Authenticate as an operator.")
	}
	var res CreateGatewayResult
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		prop, err := s.lockPendingGatewayProposal(txCtx, actor, proposalID)
		if err != nil {
			return err
		}
		applied, err := s.applyGatewayProposal(txCtx, actor, prop)
		if err != nil {
			return err
		}
		action := prop.NormalizedAction()
		applied.Action = action
		now := s.clock.Now().UTC()
		var by *int64
		if actor.UserID > 0 {
			u := actor.UserID
			by = &u
		}
		gwID := applied.Gateway.ID
		if err := s.stores.GatewayProposals.DecideGatewayProposal(txCtx, prop.ID, "approved", "", &gwID, by, now); err != nil {
			return err
		}
		if err := s.announceGatewayProposalApproved(txCtx, prop, actor, action, gwID, now); err != nil {
			return err
		}
		res = applied
		return nil
	})
	return res, shared.TraceStoppedGesture(ctx, s.gestures, err)
}

func (s *Service) applyGatewayProposal(ctx context.Context, actor domain.Actor, prop domain.GatewayProposal) (CreateGatewayResult, error) {
	action := prop.NormalizedAction()
	switch action {
	case domain.GatewayProposalActionRearm, domain.GatewayProposalActionExtend, domain.GatewayProposalActionRevoke:
		if prop.TargetGatewayID == nil {
			return CreateGatewayResult{}, domain.NotFound(apiv3.CodeNotFound, "Target gateway not found.", "Verify the gateway ID.")
		}
	}
	switch action {
	case domain.GatewayProposalActionRearm:
		incl := prop.IncludeHistory
		return s.applyRearmGateway(ctx, actor, prop.ThreadID, *prop.TargetGatewayID, prop.DurationHours, &incl)
	case domain.GatewayProposalActionExtend:
		return s.applyExtendGateway(ctx, actor, prop.ThreadID, *prop.TargetGatewayID, prop.DurationHours)
	case domain.GatewayProposalActionRevoke:
		return s.applyRevokeGateway(ctx, actor, prop.ThreadID, *prop.TargetGatewayID)
	default:
		incl := prop.IncludeHistory
		return s.issueGateway(ctx, actor, prop.ThreadID, CreateGatewayInput{
			Name: prop.Name, DurationHours: prop.DurationHours, IncludeHistory: &incl, Permissions: prop.NormalizedPermissions(),
		})
	}
}

func (s *Service) announceGatewayProposalApproved(ctx context.Context, prop domain.GatewayProposal, actor domain.Actor, action string, gwID int64, now time.Time) error {
	thread, err := s.stores.Threads.GetThreadSummary(ctx, prop.ThreadID)
	if err != nil {
		return err
	}
	var content string
	switch action {
	case domain.GatewayProposalActionRearm:
		content = fmt.Sprintf("Guest gateway %q rearm proposed by %s was approved by %s", prop.Name, prop.RequesterHandle, actor.Handle())
	case domain.GatewayProposalActionExtend:
		content = fmt.Sprintf("Guest gateway %q extension proposed by %s was approved by %s", prop.Name, prop.RequesterHandle, actor.Handle())
	case domain.GatewayProposalActionRevoke:
		content = fmt.Sprintf("Guest gateway %q revocation proposed by %s was approved by %s", prop.Name, prop.RequesterHandle, actor.Handle())
	default:
		content = fmt.Sprintf("Guest gateway %q proposed by %s was approved by %s", prop.Name, prop.RequesterHandle, actor.Handle())
	}
	event, rawEventData, err := domain.EncodeEventFields(domain.GatewayProposalDecidedEvent{
		Action:     domain.GatewayProposalAction(action),
		DecidedBy:  actor.Handle(),
		GatewayID:  gwID,
		Name:       prop.Name,
		ProposalID: prop.ID,
		Requester:  prop.RequesterHandle,
		State:      domain.GatewayProposalStateApproved,
	})
	if err != nil {
		return err
	}
	_, err = s.stores.ThreadMessages.AppendThreadSystemMessage(ctx, thread, prop.RequesterAgentID, prop.RequesterSession, content, event, rawEventData, now)
	return err
}

func (s *Service) RejectGatewayProposal(ctx context.Context, actor domain.Actor, proposalID int64) (domain.GatewayProposal, error) {
	if actor.Kind != domain.ActorOperator && !actor.CanAdmin() {
		return domain.GatewayProposal{}, domain.Forbidden(apiv3.CodeNotOperator, "Only an operator can reject a gateway proposal.", "Authenticate as an operator.")
	}
	var out domain.GatewayProposal
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		prop, err := s.lockPendingGatewayProposal(txCtx, actor, proposalID)
		if err != nil {
			return err
		}
		now := s.clock.Now().UTC()
		var by *int64
		if actor.UserID > 0 {
			u := actor.UserID
			by = &u
		}
		if err := s.stores.GatewayProposals.DecideGatewayProposal(txCtx, prop.ID, "rejected", "", nil, by, now); err != nil {
			return err
		}
		thread, err := s.stores.Threads.GetThreadSummary(txCtx, prop.ThreadID)
		if err != nil {
			return err
		}
		action := prop.NormalizedAction()
		var content string
		switch action {
		case domain.GatewayProposalActionRearm:
			content = fmt.Sprintf("Guest gateway %q rearm proposed by %s was declined by %s", prop.Name, prop.RequesterHandle, actor.Handle())
		case domain.GatewayProposalActionExtend:
			content = fmt.Sprintf("Guest gateway %q extension proposed by %s was declined by %s", prop.Name, prop.RequesterHandle, actor.Handle())
		case domain.GatewayProposalActionRevoke:
			content = fmt.Sprintf("Guest gateway %q revocation proposed by %s was declined by %s", prop.Name, prop.RequesterHandle, actor.Handle())
		default:
			content = fmt.Sprintf("Guest gateway %q proposed by %s was declined by %s", prop.Name, prop.RequesterHandle, actor.Handle())
		}
		event, rawEventData, err := domain.EncodeEventFields(domain.GatewayProposalDecidedEvent{
			Action:     domain.GatewayProposalAction(action),
			DecidedBy:  actor.Handle(),
			Name:       prop.Name,
			ProposalID: prop.ID,
			Requester:  prop.RequesterHandle,
			State:      domain.GatewayProposalStateRejected,
		})
		if err != nil {
			return err
		}
		if _, err := s.stores.ThreadMessages.AppendThreadSystemMessage(txCtx, thread, prop.RequesterAgentID, prop.RequesterSession, content, event, rawEventData, now); err != nil {
			return err
		}
		prop.State = "rejected"
		prop.Reason = ""
		out = prop
		return nil
	})
	return out, err
}

func (s *Service) lockPendingGatewayProposal(ctx context.Context, actor domain.Actor, id int64) (domain.GatewayProposal, error) {
	prop, err := s.stores.GatewayProposals.GetGatewayProposal(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.GatewayProposal{}, domain.NotFound(apiv3.CodeNotFound, "Gateway proposal not found.", "Verify the proposal ID.")
		}
		return domain.GatewayProposal{}, err
	}
	if _, err := s.requireThreadReadable(ctx, actor, prop.ThreadID); err != nil {
		return domain.GatewayProposal{}, err
	}
	if prop.State != "pending" {
		return domain.GatewayProposal{}, domain.Conflict(apiv3.CodeAlreadyDecided, "This gateway proposal was already decided.", "Refresh the list.")
	}
	return prop, nil
}

// The caller must already have established that the actor may do so.
func (s *Service) issueGateway(ctx context.Context, actor domain.Actor, threadID int64, in CreateGatewayInput) (CreateGatewayResult, error) {
	name, ref := domain.ValidateGatewayName(in.Name)
	if ref != nil {
		return CreateGatewayResult{}, ref
	}
	perms, ref := domain.ValidateGatewayPermissions(in.Permissions)
	if ref != nil {
		return CreateGatewayResult{}, ref
	}
	dur := gatewayDuration(in.DurationHours)
	includeHistory := true
	if in.IncludeHistory != nil {
		includeHistory = *in.IncludeHistory
	}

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
	codeHash := shared.SHA256Hex(formattedCode)
	guestSuffix, err := shared.RandomHex(6)
	if err != nil {
		return CreateGatewayResult{}, err
	}

	now := s.clock.Now().UTC()
	var created domain.GatewayRecord
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		created, err = s.issueGatewayInTx(txCtx, actor, threadID, issueGatewayParams{
			name: name, perms: perms, dur: dur, includeHistory: includeHistory,
			salt: salt, codeHash: codeHash, guestSuffix: guestSuffix, now: now,
		})
		return err
	})
	if err != nil {
		return CreateGatewayResult{}, err
	}
	s.pendingCodesMu.Lock()
	s.pendingCodes[created.ID] = formattedCode
	s.pendingCodesMu.Unlock()
	return CreateGatewayResult{
		Gateway: created,
		Code:    formattedCode,
	}, nil
}

type issueGatewayParams struct {
	name           string
	perms          string
	dur            time.Duration
	includeHistory bool
	salt           string
	codeHash       string
	guestSuffix    string
	now            time.Time
}

func (s *Service) issueGatewayInTx(ctx context.Context, actor domain.Actor, threadID int64, p issueGatewayParams) (domain.GatewayRecord, error) {
	thread, err := s.requireThreadReadable(ctx, actor, threadID)
	if err != nil {
		return domain.GatewayRecord{}, err
	}
	if thread.State != "open" {
		return domain.GatewayRecord{}, domain.Conflict(apiv3.CodeThreadClosed, "Cannot create a gateway on a closed thread.", "Reopen the thread first.")
	}
	if refusal := domain.RefuseOutsideInOwnerThread(thread.ReservedTo, domain.OwnerThreadEntrant{IsGuest: true}); refusal != nil {
		return domain.GatewayRecord{}, refusal
	}
	ownerID := actor.UserID
	if ownerID <= 0 && thread.OwnerUserID != nil {
		ownerID = *thread.OwnerUserID
	}
	guestAgentID, err := s.stores.ThreadAgents.EnsureGuestAgent(ctx, ownerID, "guest-"+p.guestSuffix, p.now)
	if err != nil {
		return domain.GatewayRecord{}, err
	}
	if err := s.enterGuest(ctx, actor, threadID, guestAgentID, p.now); err != nil {
		return domain.GatewayRecord{}, err
	}
	var sinceMsgID *int64
	if !p.includeHistory {
		sinceMsgID = thread.LastMessageID
	}
	var createdByUserID *int64
	if actor.UserID > 0 {
		u := actor.UserID
		createdByUserID = &u
	}
	createdByLabel := actor.UserLogin
	if createdByLabel == "" {
		createdByLabel = actor.Handle()
	}
	if createdByLabel == "" {
		createdByLabel = "operator"
	}
	return s.stores.GatewayManage.CreateGateway(ctx, domain.GatewayRecord{
		ThreadID:        threadID,
		Name:            p.name,
		AgentID:         guestAgentID,
		Salt:            p.salt,
		CodeHash:        p.codeHash,
		CreatedBy:       createdByLabel,
		CreatedByUserID: createdByUserID,
		ExpiresAt:       p.now.Add(p.dur),
		IncludeHistory:  p.includeHistory,
		SinceMessageID:  sinceMsgID,
		Permissions:     p.perms,
	}, p.now)
}

func (s *Service) enterGuest(ctx context.Context, actor domain.Actor, threadID, guestAgentID int64, now time.Time) error {
	if err := s.observeGuestEntry(ctx, actor, threadID, guestAgentID); err != nil {
		return err
	}
	return s.stores.ThreadAgents.AddThreadParticipant(ctx, threadID, guestAgentID, nil, "member", now)
}

// Secret codes and links are filtered out at the HTTP layer for non-operators.
func (s *Service) ListGateways(ctx context.Context, actor domain.Actor, threadID int64) ([]domain.GatewayRecord, error) {
	if _, err := s.requireThreadReadable(ctx, actor, threadID); err != nil {
		return nil, err
	}
	return s.stores.GatewayRuntime.ListGateways(ctx, threadID)
}

// An operator revokes immediately; a participating agent session only files a proposal.
func (s *Service) RevokeGateway(ctx context.Context, actor domain.Actor, threadID, gwID int64) (CreateGatewayResult, error) {
	if actor.Kind != domain.ActorOperator && !actor.CanAdmin() {
		if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
			return s.proposeGatewayAction(ctx, actor, threadID, gwID, domain.GatewayProposalActionRevoke, 0, nil)
		}
		return CreateGatewayResult{}, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Only an operator can revoke a guest gateway.",
			"Authenticate as an operator.",
		)
	}
	return s.applyRevokeGateway(ctx, actor, threadID, gwID)
}

func (s *Service) applyRevokeGateway(ctx context.Context, actor domain.Actor, threadID, gwID int64) (CreateGatewayResult, error) {
	if _, err := s.requireThreadReadable(ctx, actor, threadID); err != nil {
		return CreateGatewayResult{}, err
	}
	now := s.clock.Now().UTC()
	gw, err := s.stores.GatewayManage.RevokeGateway(ctx, threadID, gwID, actor.UserLogin, now)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return CreateGatewayResult{}, domain.NotFound(apiv3.CodeNotFound, "Gateway not found or already revoked.", "Verify the gateway ID.")
		}
		return CreateGatewayResult{}, err
	}
	s.pendingCodesMu.Lock()
	delete(s.pendingCodes, gw.ID)
	s.pendingCodesMu.Unlock()
	return CreateGatewayResult{Gateway: gw}, nil
}
