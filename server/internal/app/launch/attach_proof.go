package launch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type unprovenLaunchResult struct {
	Detail     string            `json:"detail"`
	ReasonCode apiv3.RefusalCode `json:"reason_code"`
	WhatToDo   string            `json:"what_to_do"`
}

const (
	unprovenLaunchWhy      = "The declared session was not attached: it did not prove that it continues the protected session of its session_key."
	unprovenLaunchWhatToDo = "Launch again: the new session gets its own session_key."
)

// sessionMayTakeLaunch reads what domain.SessionMayTakeLaunch needs. It is asked
// on every way to a launch: at the declaration, by action or by key, and when
// the result of the launch arrives after it.
func (s *Service) sessionMayTakeLaunch(ctx context.Context, sess domain.SessionDetail) (bool, error) {
	key := strings.TrimSpace(sess.SessionKey)
	if s.sessions == nil || key == "" {
		return true, nil
	}
	closed, err := s.sessions.FindResumableSession(ctx, sess.AgentID, sess.SessionKey)
	if errors.Is(err, domain.ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("find the closed session before session %d: %w", sess.ID, err)
	}
	return domain.SessionMayTakeLaunch(domain.RelaunchState(sess.RelaunchState),
		domain.SessionDeclarationFound{Exists: true, SecretHash: string(closed.SecretHash)}), nil
}

// failUnprovenLaunch ends a launch whose declared session was not attached, and
// says so in its threads, so that it does not wait for a session.
func (s *Service) failUnprovenLaunch(ctx context.Context, act domain.Action, now time.Time) error {
	result, err := json.Marshal(unprovenLaunchResult{
		Detail: unprovenLaunchWhy, ReasonCode: apiv3.CodeSessionProofRequired, WhatToDo: unprovenLaunchWhatToDo,
	})
	if err != nil {
		return fmt.Errorf("encode the result of launch %d: %w", act.ID, err)
	}
	var posted []postedActionFailure
	var releasedOwnerID int64
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		posted = nil
		releasedOwnerID = 0
		seatOwnerID, txErr := s.unclaimedSeatOwnerInTx(txCtx, act.Type, domain.ActionStateFailed, act.ID)
		if txErr != nil {
			return txErr
		}
		failed, txErr := s.stores.SpawnActions.FailSpawnAction(txCtx, act.ID, result, now)
		if txErr != nil || !failed {
			return txErr
		}
		act.State = domain.ActionStateFailed
		releasedOwnerID = seatOwnerID
		posted, txErr = s.postLaunchFailedLinesInTx(txCtx, act, unprovenLaunchWhy+" "+unprovenLaunchWhatToDo, string(apiv3.CodeSessionProofRequired), now)
		return txErr
	})
	if err != nil {
		return err
	}
	s.publishPostedActionFailures(ctx, act, posted, now)
	s.publishStructuresChanged(ctx, releasedOwnerID)
	return nil
}
