package orchestration

import (
	"context"
	"errors"

	"odea/server/internal/domain"
)

func (s *Service) checkTerminationLauncher(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, spawnAct *domain.Action, actorLineage, launchRequesterSessionIDs []int64) error {
	if domain.CanTerminateSession(actor, sess.ID, sess.MachineID, actorLineage, launchRequesterSessionIDs) {
		return nil
	}
	launcherID, launcherHandle, launcherOpen, err := s.terminationLauncher(ctx, spawnAct)
	if err != nil {
		return err
	}
	return domain.NotLauncherRefusal(sess.ID, launcherID, launcherHandle, launcherOpen)
}

func (s *Service) terminationLauncher(ctx context.Context, spawnAct *domain.Action) (int64, string, bool, error) {
	if spawnAct == nil || spawnAct.RequesterSessionID == nil || *spawnAct.RequesterSessionID <= 0 {
		return 0, "", false, nil
	}
	launcherID := *spawnAct.RequesterSessionID
	sess, err := s.sessions.GetSessionByID(ctx, launcherID)
	if errors.Is(err, domain.ErrNotFound) {
		return launcherID, "", false, nil
	}
	if err != nil {
		return 0, "", false, err
	}
	return launcherID, sess.Handle(), sess.EndedAt == nil, nil
}
