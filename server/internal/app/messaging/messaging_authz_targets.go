package messaging

// Target resolution and reference visibility checks.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) resolveTargetInScope(ctx context.Context, actor domain.Actor, raw string, threadID int64, teamID *int64) (resolvedTarget, error) {
	base := strings.TrimSpace(raw)
	if idx := strings.IndexByte(base, '#'); idx >= 0 {
		base = strings.TrimSpace(base[:idx])
	}
	if target, handled, err := s.resolvePublicAgentRefTarget(ctx, raw, base, threadID); handled {
		return target, err
	}
	if target, handled, err := s.resolveDispoTarget(ctx, raw, base, teamID); handled {
		return target, err
	}
	target, err := s.resolveTarget(ctx, actor, raw)
	if err != nil {
		return resolvedTarget{}, err
	}
	return s.attachListeningLiaisonToTarget(ctx, target, teamID)
}

func (s *Service) resolvePublicAgentRefTarget(ctx context.Context, raw, base string, threadID int64) (resolvedTarget, bool, error) {
	agentID, ok := domain.ParsePublicAgentRef(base)
	if !ok {
		return resolvedTarget{}, false, nil
	}
	if threadID <= 0 {
		return resolvedTarget{}, true, domain.NotFound(
			apiv3.CodeUnknownAgent,
			fmt.Sprintf("No declared identity matches %q.", raw),
			"Use agent:<id> only for a participant of the current thread, or dispo:<n> for a team availability.",
		)
	}
	parts, err := s.stores.ParticipantReads.ListParticipants(ctx, threadID)
	if err != nil {
		return resolvedTarget{}, true, err
	}
	var matched *domain.ThreadParticipant
	for i := range parts {
		if parts[i].AgentID != agentID {
			continue
		}
		if matched == nil || (matched.SessionID == nil && parts[i].SessionID != nil) {
			p := parts[i]
			matched = &p
		}
	}
	if matched == nil {
		return resolvedTarget{}, true, domain.NotFound(
			apiv3.CodeUnknownAgent,
			fmt.Sprintf("No declared identity matches %q.", raw),
			"Check the participant reference in this thread.",
		)
	}
	return resolvedTarget{
		agentID:     matched.AgentID,
		sessionID:   matched.SessionID,
		machineID:   matched.MachineID,
		ownerUserID: matched.OwnerUserID,
		agentName:   matched.AgentName,
		agentType:   matched.AgentType,
		handle:      matched.Ref(),
		sessionRole: matched.SessionRole,
	}, true, nil
}

func (s *Service) resolveDispoTarget(ctx context.Context, raw, base string, teamID *int64) (resolvedTarget, bool, error) {
	if !strings.HasPrefix(strings.ToLower(base), "dispo:") {
		return resolvedTarget{}, false, nil
	}
	idStr := strings.TrimSpace(base[len("dispo:"):])
	availID, parseErr := strconv.ParseInt(idStr, 10, 64)
	if parseErr != nil || availID <= 0 || teamID == nil || *teamID <= 0 {
		return resolvedTarget{}, true, domain.NotFound(
			apiv3.CodeUnknownAgent,
			fmt.Sprintf("No declared identity matches %q.", raw),
			"Check the agent handle or dispo:<n> reference.",
		)
	}
	agent, machineName, lsid, sCode, sRole, ended, err := s.stores.Availability.ResolveTeamAvailabilityByID(ctx, availID, *teamID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return resolvedTarget{}, true, domain.NotFound(
				apiv3.CodeUnknownAgent,
				fmt.Sprintf("No declared identity matches %q.", raw),
				"Check the agent handle or dispo:<n> reference.",
			)
		}
		return resolvedTarget{}, true, err
	}
	if lsid == nil || *lsid <= 0 || ended {
		return resolvedTarget{}, true, domain.Conflict(
			"liaison_absente",
			"This agent's liaison session is not open: it cannot join the thread.",
			"Ask its owner to restart its liaison session.",
		)
	}
	var ownerUID int64
	if agent.UserID != nil {
		ownerUID = *agent.UserID
	}
	handle := agent.Name + "@" + machineName
	if sCode != "" {
		handle += "#" + sCode
	}
	return resolvedTarget{
		agentID:     agent.ID,
		sessionID:   lsid,
		machineID:   agent.MachineID,
		ownerUserID: ownerUID,
		agentName:   agent.Name,
		agentType:   agent.AgentType,
		handle:      handle,
		sessionRole: sRole,
	}, true, nil
}

// attachListeningLiaisonToTarget attaches the active listening liaison
// session to a team target that has none yet.
func (s *Service) attachListeningLiaisonToTarget(ctx context.Context, target resolvedTarget, teamID *int64) (resolvedTarget, error) {
	if teamID == nil || *teamID <= 0 || isHumanAgentType(target.agentType) || target.sessionID != nil {
		return target, nil
	}
	lsid, sCode, sRole, ended, found, lErr := s.stores.Availability.GetActiveListeningLiaison(ctx, target.agentID, *teamID)
	if lErr != nil {
		return resolvedTarget{}, lErr
	}
	if !found || lsid == nil || *lsid <= 0 {
		return target, nil
	}
	if ended {
		return resolvedTarget{}, domain.Conflict(
			"liaison_absente",
			"This agent's liaison session is not open: it cannot join the thread.",
			"Ask its owner to restart its liaison session.",
		)
	}
	target.sessionID = lsid
	target.sessionRole = sRole
	if sCode != "" {
		target.handle = target.handle + "#" + sCode
	}
	return target, nil
}

func (s *Service) resolveTarget(ctx context.Context, actor domain.Actor, raw string) (resolvedTarget, error) {
	parsed, ref := domain.ParseAgentTarget(raw)
	if ref != nil {
		return resolvedTarget{}, ref
	}
	if parsed.SessionCode != "" {
		return s.resolveTargetBySessionCode(ctx, actor, parsed)
	}
	agent, machineName, err := s.stores.AgentResolution.ResolveAgentByHandle(ctx, actor.UserID, parsed.AgentName, parsed.MachineName)
	if err != nil {
		target, handled, hErr := s.resolveHumanAgentTarget(ctx, actor, parsed, err)
		if hErr != nil {
			return resolvedTarget{}, hErr
		}
		if handled {
			return target, nil
		}
		if errors.Is(err, domain.ErrNotFound) {
			return resolvedTarget{}, domain.NotFound(
				apiv3.CodeUnknownAgent,
				fmt.Sprintf("Unknown agent %q.", raw),
				"Verify the agent@machine address and ensure the agent has declared a session.",
			)
		}
		return resolvedTarget{}, err
	}
	var resolvedOwnerID int64
	if agent.UserID != nil {
		resolvedOwnerID = *agent.UserID
	}
	if target, handled, err := s.resolveAgentLiveSessionTarget(ctx, actor, agent, machineName, resolvedOwnerID); handled || err != nil {
		return target, err
	}
	return resolvedTarget{
		agentID:     agent.ID,
		machineID:   agent.MachineID,
		ownerUserID: resolvedOwnerID,
		agentName:   agent.Name,
		agentType:   agent.AgentType,
		handle:      agent.Name + "@" + machineName,
	}, nil
}

func (s *Service) resolveTargetBySessionCode(ctx context.Context, actor domain.Actor, parsed domain.AgentTarget) (resolvedTarget, error) {
	sess, err := s.stores.AgentResolution.ResolveSessionByCode(ctx, actor.UserID, parsed.SessionCode)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return resolvedTarget{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Unknown session code %q.", parsed.SessionCode),
				"Verify the target session code (see `odea pulse`) and retry.",
			)
		}
		return resolvedTarget{}, err
	}
	relay, redirect, err := s.followSessionToWrite(ctx, actor, parsed, sess)
	if err != nil {
		return resolvedTarget{}, err
	}
	sid := relay.ID
	return resolvedTarget{
		agentID:     relay.AgentID,
		sessionID:   &sid,
		machineID:   relay.MachineID,
		ownerUserID: relay.OwnerUserID,
		agentName:   relay.AgentName,
		agentType:   relay.AgentType,
		handle:      relay.Handle() + "#" + relay.Code,
		sessionRole: relay.Role,
		redirect:    redirect,
	}, nil
}

func (s *Service) followSessionToWrite(ctx context.Context, actor domain.Actor, parsed domain.AgentTarget, named domain.SessionDetail) (domain.SessionDetail, *domain.SessionRedirect, error) {
	address := ""
	if parsed.AgentName != "" {
		address = parsed.AgentName + "@" + parsed.MachineName
	}
	relay, moved, hadAddress, err := s.stores.AgentResolution.ResolveRelayToWrite(ctx, actor.UserID, named.ID, address)
	if err != nil {
		return domain.SessionDetail{}, nil, err
	}
	if address != "" && !hadAddress && !strings.EqualFold(named.Handle(), address) {
		return domain.SessionDetail{}, nil, domain.NotFound(
			apiv3.CodeUnknownSession,
			fmt.Sprintf("Session #%s belongs to %s, not %s.", named.Code, named.Handle(), address),
			fmt.Sprintf("Use %s#%s or the bare #%s.", named.Handle(), named.Code, named.Code),
		)
	}
	if !moved {
		relay = named
	}
	current := relay
	relay, _, live, err := domain.ResolveLiveHandoffSuccessor(current, func(sessionID int64) (domain.SessionDetail, bool, error) {
		return s.stores.AgentResolution.ResolveHandoffSuccessor(ctx, actor.UserID, sessionID)
	})
	if err != nil {
		return domain.SessionDetail{}, nil, err
	}
	if !live {
		why := fmt.Sprintf("Session %s#%s has ended.", named.Handle(), named.Code)
		handedOver := current.ID != named.ID && named.EndedAt == nil
		if handedOver {
			why = fmt.Sprintf("Session %s#%s has ended: %s#%s handed over to it.", current.Handle(), current.Code, named.Handle(), named.Code)
		}
		return domain.SessionDetail{}, nil, domain.Conflict(
			apiv3.CodeSessionEnded,
			why,
			s.endedRelayHint(ctx, actor, named.AgentID, handedOver),
		)
	}
	if relay.Code == named.Code {
		return relay, nil, nil
	}
	return relay, &domain.SessionRedirect{FromCode: named.Code, ToCode: relay.Code}, nil
}

func (s *Service) endedRelayHint(ctx context.Context, actor domain.Actor, agentID int64, handedOver bool) string {
	others, listErr := s.stores.AgentResolution.ListLiveSessionsByAgent(ctx, actor.UserID, agentID)
	var reachable []domain.SessionDetail
	if listErr == nil { // best effort: only the hint of the refusal is poorer
		for _, other := range others {
			_, moved, _, err := s.stores.AgentResolution.ResolveRelayToWrite(ctx, actor.UserID, other.ID, "")
			if err == nil && !moved {
				reachable = append(reachable, other)
			}
			handedOver = handedOver || moved
		}
	}
	switch {
	case len(reachable) > 0:
		return "Live sessions of this agent: " + formatSessionList(reachable) + "."
	case handedOver:
		return "No session takes over from it: post in the thread without naming this session, or write to another agent."
	case actor.Kind == domain.ActorOperator:
		return "Pick an active session of this agent."
	}
	return "Pick a live session of this agent with `odea pulse`."
}

func collectSessionRedirects(targets []resolvedTarget) []domain.SessionRedirect {
	var out []domain.SessionRedirect
	var seen map[string]struct{}
	for _, t := range targets {
		if t.redirect == nil {
			continue
		}
		key := t.redirect.FromCode + "->" + t.redirect.ToCode
		if seen == nil {
			seen = make(map[string]struct{}, len(targets))
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, *t.redirect)
	}
	return out
}

// resolveHumanAgentTarget resolves an @odea human login as a fallback when
// no agent declares that handle.
func (s *Service) resolveHumanAgentTarget(ctx context.Context, actor domain.Actor, parsed domain.AgentTarget, resolveErr error) (resolvedTarget, bool, error) {
	if !errors.Is(resolveErr, domain.ErrNotFound) || !domain.IsHumanAddressSuffix(parsed.MachineName) || s.auth == nil {
		return resolvedTarget{}, false, nil
	}
	user, uErr := s.auth.GetUserByLogin(ctx, parsed.AgentName)
	if uErr != nil && !errors.Is(uErr, domain.ErrNotFound) {
		return resolvedTarget{}, false, uErr
	}
	if uErr != nil || user.State != "active" || !user.Kind.KnownToOthers() {
		return resolvedTarget{}, false, nil
	}
	allowed := user.ID == actor.UserID
	if !allowed && actor.UserID > 0 {
		shared, sErr := s.stores.TeamMembership.UsersShareTeam(ctx, actor.UserID, user.ID)
		if sErr != nil {
			return resolvedTarget{}, false, sErr
		}
		allowed = shared
	}
	if !allowed {
		return resolvedTarget{}, false, nil
	}
	hAgent, hErr := s.stores.AgentIdentity.EnsureHumanAgent(ctx, user, s.clock.Now().UTC())
	if hErr != nil {
		return resolvedTarget{}, false, hErr
	}
	return resolvedTarget{
		agentID:     hAgent.ID,
		machineID:   hAgent.MachineID,
		ownerUserID: user.ID,
		agentName:   hAgent.Name,
		agentType:   hAgent.AgentType,
		handle:      domain.FormatHumanHandle(hAgent.Name),
	}, true, nil
}

// resolveAgentLiveSessionTarget resolves a non-human agent through its sole
// live session, refusing ambiguous bare addresses.
func (s *Service) resolveAgentLiveSessionTarget(ctx context.Context, actor domain.Actor, agent domain.Agent, machineName string, resolvedOwnerID int64) (resolvedTarget, bool, error) {
	if isHumanAgentType(agent.AgentType) {
		return resolvedTarget{}, false, nil
	}
	live, lErr := s.stores.AgentResolution.ListLiveSessionsByAgent(ctx, actor.UserID, agent.ID)
	if lErr != nil {
		return resolvedTarget{}, false, lErr
	}
	switch {
	case len(live) > 1:
		return resolvedTarget{}, true, domain.InvalidInput(
			apiv3.CodeAmbiguousTarget,
			fmt.Sprintf("%s@%s has %d live sessions; a bare agent address is ambiguous.", agent.Name, machineName, len(live)),
			"Address one session explicitly with its #<code>: "+formatSessionList(live)+".",
		)
	case len(live) == 1:
		sess := live[0]
		sid := sess.ID
		return resolvedTarget{
			agentID:     sess.AgentID,
			sessionID:   &sid,
			machineID:   sess.MachineID,
			ownerUserID: resolvedOwnerID,
			agentName:   sess.AgentName,
			agentType:   sess.AgentType,
			handle:      sess.Handle() + "#" + sess.Code,
			sessionRole: sess.Role,
		}, true, nil
	}
	return resolvedTarget{}, false, nil
}

func soleParticipatingSessions(parts []domain.ThreadParticipant) map[int64]*domain.ThreadParticipant {
	out := make(map[int64]*domain.ThreadParticipant, len(parts))
	for i := range parts {
		part := parts[i]
		if isHumanAgentType(part.AgentType) || part.SessionID == nil {
			continue
		}
		existing, seen := out[part.AgentID]
		if !seen {
			out[part.AgentID] = &part
			continue
		}
		if existing != nil && existing.SessionID != nil && *existing.SessionID != *part.SessionID {
			out[part.AgentID] = nil
		}
	}
	return out
}

func bindParticipatingSessionTarget(ctx context.Context, target resolvedTarget, loader *lazyPostParts) (resolvedTarget, error) {
	if target.sessionID != nil || isHumanAgentType(target.agentType) {
		return target, nil
	}
	parts, err := loader.load(ctx)
	if err != nil {
		return resolvedTarget{}, err
	}
	sole := soleParticipatingSessions(parts)[target.agentID]
	if sole == nil || sole.SessionID == nil {
		return target, nil
	}
	sid := *sole.SessionID
	target.sessionID = &sid
	if target.sessionRole == "" {
		target.sessionRole = sole.SessionRole
	}
	if sole.SessionCode != "" && !strings.Contains(target.handle, "#") {
		target.handle += "#" + sole.SessionCode
	}
	return target, nil
}

func formatSessionList(list []domain.SessionDetail) string {
	parts := make([]string, 0, len(list))
	for _, d := range list {
		item := d.Handle() + "#" + d.Code
		if role := strings.TrimSpace(d.Role); role != "" {
			item += fmt.Sprintf(" %q", role)
		}
		parts = append(parts, item)
	}
	return strings.Join(parts, ", ")
}

func (s *Service) verifyRefersToVisible(ctx context.Context, actor domain.Actor, creator resolvedActorIdentity, refThreadID int64) error {
	notFoundErr := domain.NotFound(
		apiv3.CodeNotFound,
		fmt.Sprintf("Referenced thread %d was not found.", refThreadID),
		"Specify a thread ID within your scope or omit refers_to.",
	)
	refTh, err := s.stores.ThreadQueries.GetThread(ctx, refThreadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return notFoundErr
		}
		return err
	}
	var isPart bool
	if creator.agentID > 0 {
		_, isPart, err = s.stores.ParticipantReads.FindParticipant(ctx, refTh.ID, creator.agentID, creator.sessionID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}
	switch {
	case refTh.Scope == domain.ThreadScopePersonal:
		return s.refersToVisibleInPersonalThread(ctx, actor, creator, refTh, isPart, notFoundErr)
	case refTh.TeamVisibility == "participants":
		return s.refersToVisibleInParticipantsTeamThread(ctx, actor, refTh, isPart, notFoundErr)
	default:
		return s.refersToVisibleInOpenTeamThread(ctx, actor, creator, refTh, isPart, notFoundErr)
	}
}

// visibleWhenGranted answers notFoundErr only when every grant was read and none holds.
func visibleWhenGranted(notFoundErr error, grants ...func() (bool, error)) error {
	for _, grant := range grants {
		ok, err := grant()
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if ok {
			return nil
		}
	}
	return notFoundErr
}

func (s *Service) admittedAgentGrant(ctx context.Context, threadID, userID int64) func() (bool, error) {
	return func() (bool, error) {
		return s.stores.ThreadGrants.UserHasAdmittedAgentInThread(ctx, threadID, userID)
	}
}

func (s *Service) humanParticipantGrant(ctx context.Context, threadID, userID int64) func() (bool, error) {
	return func() (bool, error) {
		return s.stores.ThreadGrants.UserIsHumanParticipantInThread(ctx, threadID, userID)
	}
}

func (s *Service) activeAgentGrant(ctx context.Context, threadID, agentID int64) func() (bool, error) {
	return func() (bool, error) {
		return s.stores.ThreadGrants.HasActiveThreadAgentGrant(ctx, threadID, agentID)
	}
}

func (s *Service) refersToVisibleInPersonalThread(ctx context.Context, actor domain.Actor, creator resolvedActorIdentity, refTh domain.Thread, isPart bool, notFoundErr error) error {
	if refTh.OwnerUserID != nil && *refTh.OwnerUserID == actor.UserID {
		return nil
	}
	if isPart {
		return nil
	}
	var grants []func() (bool, error)
	if actor.Kind == domain.ActorOperator && actor.UserID > 0 {
		grants = append(grants, s.admittedAgentGrant(ctx, refTh.ID, actor.UserID), s.humanParticipantGrant(ctx, refTh.ID, actor.UserID))
	}
	if actor.Kind == domain.ActorSession && creator.agentID > 0 {
		grants = append(grants, s.activeAgentGrant(ctx, refTh.ID, creator.agentID))
	}
	return visibleWhenGranted(notFoundErr, grants...)
}

func (s *Service) refersToVisibleInParticipantsTeamThread(ctx context.Context, actor domain.Actor, refTh domain.Thread, isPart bool, notFoundErr error) error {
	if actor.Kind == domain.ActorSession {
		if isPart {
			return nil
		}
		return notFoundErr
	}
	if actor.UserID <= 0 {
		return notFoundErr
	}
	return visibleWhenGranted(notFoundErr, s.admittedAgentGrant(ctx, refTh.ID, actor.UserID), s.humanParticipantGrant(ctx, refTh.ID, actor.UserID))
}

func (s *Service) refersToVisibleInOpenTeamThread(ctx context.Context, actor domain.Actor, creator resolvedActorIdentity, refTh domain.Thread, isPart bool, notFoundErr error) error {
	if isPart {
		return nil
	}
	var grants []func() (bool, error)
	if actor.Kind == domain.ActorSession && creator.agentID > 0 {
		if refTh.TeamID != nil && *refTh.TeamID > 0 {
			grants = append(grants, func() (bool, error) {
				return s.stores.Availability.HasActiveLiaisonAvailability(ctx, creator.agentID, *refTh.TeamID, creator.sessionID, "any")
			})
		}
		return visibleWhenGranted(notFoundErr, append(grants, s.activeAgentGrant(ctx, refTh.ID, creator.agentID))...)
	}
	if actor.UserID <= 0 {
		return notFoundErr
	}
	if refTh.TeamID != nil && *refTh.TeamID > 0 {
		grants = append(grants, func() (bool, error) {
			return s.stores.TeamMembership.IsTeamMember(ctx, *refTh.TeamID, actor.UserID)
		})
	}
	return visibleWhenGranted(notFoundErr, append(grants, s.admittedAgentGrant(ctx, refTh.ID, actor.UserID), s.humanParticipantGrant(ctx, refTh.ID, actor.UserID))...)
}
