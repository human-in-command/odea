package handoff

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const maxToolFallbackAttempts = 8

type handoffFallbackError struct {
	err        error
	triedTools []string
}

func (e *handoffFallbackError) Error() string { return e.err.Error() }
func (e *handoffFallbackError) Unwrap() error { return e.err }

func triedToolsFromError(err error) []string {
	var fe *handoffFallbackError
	if errors.As(err, &fe) {
		return fe.triedTools
	}
	return nil
}

func toolAlreadyTried(tried []string, tool string) bool {
	norm := strings.ToLower(strings.TrimSpace(domain.NormalizeToolAlias(tool)))
	if norm == "" {
		return false
	}
	return slices.Contains(tried, norm)
}

func prepareWithToolFallback(
	initialTried []string,
	fallbackTool string,
	allowFallback bool,
	tryOne func(tried []string) (preparedHandoff, error),
) (preparedHandoff, []string, error) {
	tried := normalizeTriedTools(initialTried)
	prep, firstErr := tryOne(tried)
	if firstErr == nil {
		if len(tried) > 0 && toolAlreadyTried(tried, prep.Tool) {
			return preparedHandoff{TriedTools: tried}, tried, domain.Conflict(
				apiv3.CodeInvalidField,
				"No remaining eligible tool could launch the successor.",
				"Approve another tool or repository on the target machine.",
			)
		}
		if len(tried) > 0 {
			prep.TriedTools = tried
		}
		return prep, tried, nil
	}
	if !allowFallback || !domain.HandoffRefusalAllowsToolFallback(firstErr) {
		return prep, tried, firstErr
	}
	lastTool := prep.Tool
	if lastTool == "" {
		lastTool = fallbackTool
	}
	for range maxToolFallbackAttempts {
		nextTried := domain.AppendTriedTool(tried, lastTool)
		if len(nextTried) == len(tried) {
			break
		}
		tried = nextTried
		candidate, retryErr := tryOne(tried)
		if retryErr == nil {
			if toolAlreadyTried(tried, candidate.Tool) {
				break
			}
			candidate.TriedTools = tried
			candidate.LaunchChoice = domain.ChoiceOdea
			return candidate, tried, nil
		}
		var retryRef *domain.Refusal
		if errors.Is(retryErr, domain.ErrConflict) && !errors.As(retryErr, &retryRef) {
			break
		}
		if !domain.HandoffRefusalAllowsToolFallback(retryErr) {
			return candidate, tried, retryErr
		}
		if candidate.Tool != "" {
			lastTool = candidate.Tool
		} else {
			break
		}
	}
	return preparedHandoff{TriedTools: tried}, tried, &handoffFallbackError{err: firstErr, triedTools: tried}
}

func normalizeTriedTools(tools []string) []string {
	var out []string
	for _, t := range tools {
		out = domain.AppendTriedTool(out, t)
	}
	return out
}

func mergeTriedTools(lists ...[]string) []string {
	var out []string
	for _, list := range lists {
		for _, t := range list {
			out = domain.AppendTriedTool(out, t)
		}
	}
	return out
}

func (s *Service) recordWakeLaunchRefusal(
	ctx context.Context,
	predecessor domain.SessionDetail,
	handoffID, wakeThreadID int64,
	err error,
	now time.Time,
) {
	if !shouldRecordWakeLaunchRefusal(err) || predecessor.OwnerUserID <= 0 || predecessor.MachineID <= 0 {
		return
	}
	sid := predecessor.ID
	hid := handoffID
	var tid *int64
	if wakeThreadID > 0 {
		v := wakeThreadID
		tid = &v
	}
	tried := triedToolsFromError(err)
	if len(tried) == 0 {
		tried = domain.AppendTriedTool(nil, domain.InferSessionTool(predecessor.Adapter, predecessor.AgentType))
	}
	s.recordLaunchRefusalBestEffort(ctx, domain.LaunchRefusal{
		OwnerUserID: predecessor.OwnerUserID,
		Kind:        domain.LaunchRefusalKindHibernateWake,
		MachineID:   predecessor.MachineID,
		SessionID:   &sid,
		HandoffID:   &hid,
		ThreadID:    tid,
		Repo:        predecessor.Repo,
		ReasonCode:  domain.LaunchRefusalReasonCode(err),
		Reason:      domain.LaunchRefusalReasonText(err),
		TriedTools:  tried,
		OccurredAt:  now,
	})
}

func (s *Service) recordAutoHandoffLaunchRefusal(
	ctx context.Context,
	sess domain.SessionDetail,
	err error,
	now time.Time,
) {
	if !shouldRecordAutoHandoffLaunchRefusal(err) || sess.OwnerUserID <= 0 || sess.MachineID <= 0 {
		return
	}
	sid := sess.ID
	tried := triedToolsFromError(err)
	if len(tried) == 0 {
		tried = domain.AppendTriedTool(nil, domain.InferSessionTool(sess.Adapter, sess.AgentType))
	}
	s.recordLaunchRefusalBestEffort(ctx, domain.LaunchRefusal{
		OwnerUserID: sess.OwnerUserID,
		Kind:        domain.LaunchRefusalKindAutoHandoff,
		MachineID:   sess.MachineID,
		SessionID:   &sid,
		Repo:        sess.Repo,
		ReasonCode:  domain.LaunchRefusalReasonCode(err),
		Reason:      domain.LaunchRefusalReasonText(err),
		TriedTools:  tried,
		OccurredAt:  now,
	})
}

func (s *Service) recordLaunchRefusalBestEffort(ctx context.Context, refusal domain.LaunchRefusal) {
	if s.stores.LaunchRefusals == nil || refusal.OwnerUserID <= 0 || refusal.MachineID <= 0 || !refusal.Kind.Valid() {
		return
	}
	if _, err := s.stores.LaunchRefusals.RecordLaunchRefusal(ctx, refusal); err != nil {
		s.deferredLogger().Warn("record launch refusal failed",
			slog.String("kind", string(refusal.Kind)),
			slog.Int64("owner_user_id", refusal.OwnerUserID),
			slog.Int64("machine_id", refusal.MachineID),
			slog.String("error", err.Error()),
		)
	}
}

func (s *Service) resolveLaunchRefusalsForHandoff(ctx context.Context, handoffID int64, now time.Time) {
	if s.stores.LaunchRefusals == nil || handoffID <= 0 {
		return
	}
	if err := s.stores.LaunchRefusals.ResolveLaunchRefusalsForHandoff(ctx, handoffID, now); err != nil {
		s.deferredLogger().Warn("resolve launch refusals for handoff failed",
			slog.Int64("handoff_id", handoffID),
			slog.String("error", err.Error()),
		)
	}
}

func (s *Service) resolveLaunchRefusalsForSession(ctx context.Context, sessionID int64, now time.Time) {
	if s.stores.LaunchRefusals == nil || sessionID <= 0 {
		return
	}
	if err := s.stores.LaunchRefusals.ResolveLaunchRefusalsForSession(ctx, sessionID, now); err != nil {
		s.deferredLogger().Warn("resolve launch refusals for session failed",
			slog.Int64("session_id", sessionID),
			slog.String("error", err.Error()),
		)
	}
}

func shouldRecordWakeLaunchRefusal(err error) bool {
	if err == nil || launchapp.RetriableWake(err) || errors.Is(err, domain.ErrUnavailable) {
		return false
	}
	return true
}

func shouldRecordAutoHandoffLaunchRefusal(err error) bool {
	if err == nil || errors.Is(err, domain.ErrUnavailable) {
		return false
	}
	var ref *domain.Refusal
	if errors.As(err, &ref) {
		switch ref.Code {
		case apiv3.CodeHandoffInProgress, apiv3.CodeHandoffCompleted, apiv3.CodeSessionEnded:
			return false
		}
	}
	return true
}

func (s *Service) checkDepositToolGuards(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, prep *preparedHandoff) error {
	if err := s.checkHandoffToolNotSuspended(ctx, sess, prep.Tool); err != nil {
		return err
	}
	if err := s.checkHandoffRepositoryApproved(ctx, actor, sess, prep.Tool); err != nil {
		return err
	}
	targetMajor, consent, err := s.handoffSetupRefusal(ctx, actor.Kind, sess, prep.Tool)
	if err != nil {
		return err
	}
	if consent != nil {
		return depositRefusal(consent, actor.Kind)
	}
	if prep.TargetMajor == "" {
		prep.TargetMajor = targetMajor
	}
	return nil
}

func (s *Service) verifyDepositToolOrFallback(
	ctx context.Context,
	actor domain.Actor,
	sess domain.SessionDetail,
	handoff domain.Handoff,
	handoffParams handoffParameters,
	prep *preparedHandoff,
) error {
	firstErr := s.checkDepositToolGuards(ctx, actor, sess, prep)
	if firstErr == nil {
		return nil
	}
	allowFallback := domain.HandoffAllowsToolFallback(handoff.TriggerKind, prep.LaunchChoice, handoffParams.ToolNamed, handoffParams.ToolAccountID)
	if !allowFallback || !domain.HandoffRefusalAllowsToolFallback(firstErr) {
		return firstErr
	}
	initialTried := domain.AppendTriedTool(handoffParams.TriedTools, prep.Tool)
	alt, _, altErr := prepareWithToolFallback(initialTried, "", true, func(tried []string) (preparedHandoff, error) {
		cand, pErr := s.prepareHandoffLaunch(ctx, sess, RequestHandoffInput{
			Level:          handoffParams.Level,
			PromptCacheTTL: reprepareCacheRequest(handoffParams.PromptCacheTTL),
			Reason:         handoff.Reason,
			TriggerKind:    handoff.TriggerKind,
			UnknownRank:    domain.StandardRank,
			SetupByOdea:    !handoffParams.RequesterNamed,
			OwnerChose:     handoffParams.ownerChose(handoff),
			ActorKind:      actor.Kind,
			TriedTools:     tried,
		})
		if pErr != nil {
			return cand, pErr
		}
		if _, err := s.departBelowMax(ctx, sess, handoff, handoffParams, false, &cand, tried); err != nil {
			return cand, err
		}
		if err := s.checkDepositToolGuards(ctx, actor, sess, &cand); err != nil {
			return cand, err
		}
		cand.LaunchChoice = domain.ChoiceOdea
		return cand, nil
	})
	if altErr != nil {
		if errors.Is(altErr, domain.ErrUnavailable) {
			return altErr
		}
		return firstErr
	}
	alt.FallbackCredit = alt.FallbackCredit || prep.FallbackCredit
	*prep = alt
	return nil
}
