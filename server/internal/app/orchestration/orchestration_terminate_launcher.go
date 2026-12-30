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
	launcher, err := s.terminationLauncher(ctx, spawnAct)
	if err != nil {
		return err
	}
	return domain.NotLauncherRefusal(sess.ID, launcher)
}

func (s *Service) terminationLauncher(ctx context.Context, spawnAct *domain.Action) (domain.TerminationLauncher, error) {
	var launcher domain.TerminationLauncher
	if spawnAct == nil || spawnAct.RequesterSessionID == nil || *spawnAct.RequesterSessionID <= 0 {
		return launcher, nil
	}
	launcher.SessionID = *spawnAct.RequesterSessionID
	sess, err := s.sessions.GetSessionByID(ctx, launcher.SessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return launcher, nil
	}
	if err != nil {
		return launcher, err
	}
	launcher.Handle = sess.Handle()
	launcher.Open = sess.EndedAt == nil
	return launcher, nil
}
