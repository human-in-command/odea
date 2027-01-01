package launch

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

func (s *Service) seatLaunchedSessionInTx(txCtx context.Context, act domain.Action, sess domain.SessionDetail, now time.Time) error {
	if s.stores.Seats == nil {
		return nil
	}
	arrival, err := s.stores.Seats.SeatLaunchedSession(txCtx, act.ID, sess.ID, now)
	if err != nil || !arrival.Lost {
		return err
	}
	if err := s.stores.Seats.SignalCurrentRelay(txCtx, sess.ID, arrival.LineToSession(act.ID), now); err != nil {
		return err
	}
	if act.RequesterSessionID == nil {
		return nil
	}
	return s.stores.Seats.SignalCurrentRelay(txCtx, *act.RequesterSessionID, arrival.LineToLauncher(act.ID, fmt.Sprintf("%s#%s", sess.Handle(), sess.Code)), now)
}

func (s *Service) seatLateSession(ctx context.Context, act domain.Action, sess domain.SessionDetail) error {
	allowed, err := s.sessionMayTakeLaunch(ctx, sess)
	if err != nil || !allowed {
		return err
	}
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		now := s.clock.Now().UTC()
		if err := s.seatLaunchedSessionInTx(txCtx, act, sess, now); err != nil {
			return err
		}
		return s.enterSeatThreadsInTx(txCtx, sess, now)
	})
}

func (s *Service) enterSeatThreadsInTx(txCtx context.Context, sess domain.SessionDetail, now time.Time) error {
	if s.stores.Seats == nil {
		return nil
	}
	return s.stores.Seats.EnterSeatThreads(txCtx, sess.ID, now)
}

func launchExpired(act domain.Action) bool {
	var result struct {
		Expired bool `json:"expired"`
	}
	return act.State == domain.ActionStateFailed && json.Unmarshal(act.Result, &result) == nil && result.Expired
}
