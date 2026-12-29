package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

func (s *Service) notifyParentOutageIfNeeded(
	ctx context.Context,
	blocked creditBlockedSession,
	inputs *creditFailoverInputs,
	now time.Time,
) (int, *pendingMachineEvent) {
	if s.stores.ParentOutage == nil || s.stores.ThreadOutputs == nil {
		return 0, nil
	}
	hasParent := blocked.sess.ParentSessionID != nil && *blocked.sess.ParentSessionID > 0
	if !hasParent {
		return 0, nil
	}
	var resetsAt *time.Time
	switch blocked.cause {
	case domain.UnavailableCauseExhausted:
		resetsAt = blocked.window.ResetsAt
	case domain.UnavailableCauseTurnCut:
		resetsAt = domain.TurnCutResetsAt(
			inputs.board.StateOf(blocked.account).Windows,
			domain.ScopesForModel(blocked.tool, blocked.sess.Model, blocked.provider),
			now,
		)
	}
	episodeKey := domain.ParentOutageEpisodeKey(
		blocked.cause,
		resetsAt,
		blocked.suspendedAt,
		blocked.sess.TurnCutAt,
		now,
	)
	dec := domain.DecideParentOutageNotice(domain.ParentOutageNoticeInput{
		HasParentSession:    hasParent,
		ChildEnded:          blocked.sess.HasPendingTerminate,
		Cause:               blocked.cause,
		BlockingOpenRequest: blocked.awaited,
		EpisodeKey:          episodeKey,
		NotifiedEpisodeKey:  blocked.sess.ParentOutageEpisode,
	})
	if !dec.Notify {
		return 0, nil
	}
	target, err := s.stores.ParentOutage.ResolveLiveParentSession(ctx, *blocked.sess.ParentSessionID)
	if err != nil {
		s.logger.Warn("parent outage notice: resolve parent session failed",
			slog.Int64("child_session_id", blocked.sess.SessionID),
			slog.Int64("parent_session_id", *blocked.sess.ParentSessionID),
			slog.String("error", err.Error()),
		)
		return 0, nil
	}
	if target == nil {
		return 0, nil
	}
	childLabel := fmt.Sprintf("%s@%s#%s", blocked.sess.AgentName, blocked.sess.MachineName, blocked.sess.Code)
	if target.OwnerUserID > 0 && blocked.sess.OwnerUserID > 0 && target.OwnerUserID != blocked.sess.OwnerUserID {
		childLabel = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
			OwnerDisplayName: blocked.sess.OwnerDisplayName,
			AgentType:        blocked.tool,
		}).Name
	}
	threads := creditAlertHeldThreads(blocked, inputs)
	if len(threads) == 0 {
		threads = blocked.sess.WaitingThreadIDs
	}
	var primaryThreadID *int64
	if len(threads) > 0 && threads[0] > 0 {
		tid := threads[0]
		primaryThreadID = &tid
	}
	line := domain.BuildParentOutageNoticeLine(domain.ParentOutageNoticeLineInput{
		ChildLabel: childLabel,
		Cause:      blocked.cause,
		ResetsAt:   resetsAt,
		ThreadIDs:  threads,
	})
	return s.emitParentOutageBreadcrumb(ctx, blocked, target, primaryThreadID, dec.EpisodeKey, line, now)
}

func (s *Service) emitParentOutageBreadcrumb(
	ctx context.Context,
	blocked creditBlockedSession,
	target *workerports.ParentOutageTarget,
	primaryThreadID *int64,
	episodeKey string,
	line string,
	now time.Time,
) (int, *pendingMachineEvent) {
	var (
		notified bool
		bcID     int64
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		claimed, txErr := s.stores.ParentOutage.ClaimParentOutageEpisode(txCtx, blocked.sess.SessionID, episodeKey)
		if txErr != nil || !claimed {
			return txErr
		}
		bcID, txErr = s.stores.ThreadOutputs.InsertBreadcrumb(
			txCtx,
			target.AgentID,
			&target.SessionID,
			primaryThreadID,
			domain.BreadcrumbKindSignal,
			line,
			&blocked.sess.AgentID,
			now,
		)
		if txErr != nil {
			return txErr
		}
		notified = true
		return nil
	})
	if err != nil {
		s.logger.Warn("parent outage notice not written",
			slog.Int64("child_session_id", blocked.sess.SessionID),
			slog.Int64("parent_session_id", target.SessionID),
			slog.String("error", err.Error()),
		)
		return 0, nil
	}
	if !notified {
		return 0, nil
	}
	if target.MachineID <= 0 {
		return 1, nil
	}
	sid := target.SessionID
	tid := int64(0)
	if primaryThreadID != nil {
		tid = *primaryThreadID
	}
	return 1, &pendingMachineEvent{
		MachineID:    target.MachineID,
		DeliveryOnly: true,
		Event: domain.LiveBreadcrumbCreated{
			BreadcrumbID: bcID,
			SessionID:    &sid,
			ThreadID:     tid,
			ToAgentID:    target.AgentID,
		},
	}
}

func (s *Service) clearRecoveredParentOutageEpisodes(ctx context.Context, ownerID int64, stillBlockedIDs []int64) {
	if s.stores.ParentOutage == nil {
		return
	}
	if err := s.stores.ParentOutage.ClearRecoveredParentOutageEpisodes(ctx, ownerID, stillBlockedIDs); err != nil {
		s.logger.Warn("parent outage notice: clear recovered episodes failed",
			slog.Int64("owner_user_id", ownerID),
			slog.String("error", err.Error()),
		)
	}
}
