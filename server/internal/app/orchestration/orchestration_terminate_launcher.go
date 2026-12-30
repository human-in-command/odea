package orchestration

import (
	"context"
	"errors"

	"odea/server/internal/domain"
)

func (s *Service) checkTerminationLauncher(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, actorLineage, launchRequesterSessionIDs []int64) error {
	if domain.CanTerminateSession(actor, sess.ID, sess.MachineID, actorLineage, launchRequesterSessionIDs) {
		return nil
	}
	launcherID, launcherHandle, launcherOpen, err := s.terminationLauncher(ctx, sess.ID, launchRequesterSessionIDs)
	if err != nil {
		return err
	}
	return domain.NotLauncherRefusal(sess.ID, launcherID, launcherHandle, launcherOpen)
}

func (s *Service) terminationLauncher(ctx context.Context, targetID int64, launchRequesterSessionIDs []int64) (int64, string, bool, error) {
	var first int64
	for _, requesterID := range launchRequesterSessionIDs {
		if requesterID <= 0 || requesterID == targetID {
			continue
		}
		if first == 0 {
			first = requesterID
		}
		openID, handle, found, err := s.openSessionInLineage(ctx, targetID, requesterID)
		if err != nil {
			return 0, "", false, err
		}
		if found {
			return openID, handle, true, nil
		}
	}
	return first, "", false, nil
}

func (s *Service) openSessionInLineage(ctx context.Context, targetID, sessionID int64) (int64, string, bool, error) {
	if s.sessions == nil {
		return 0, "", false, nil
	}
	lineage := []int64{sessionID}
	if s.stores.Authz != nil {
		lin, err := s.stores.Authz.GetSessionLineage(ctx, sessionID)
		if err != nil {
			return 0, "", false, err
		}
		lineage = lin
	}
	for _, id := range lineage {
		if id <= 0 || id == targetID {
			continue
		}
		sess, err := s.sessions.GetSessionByID(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return 0, "", false, err
		}
		if sess.EndedAt == nil {
			return id, sess.Handle(), true, nil
		}
	}
	return 0, "", false, nil
}
