package messaging

import (
	"context"
	"fmt"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) CreateThread(ctx context.Context, actor domain.Actor, in CreateThreadInput) (domain.ThreadDetail, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallCreateThread, Subject: openSubject(in)}
	return shared.MakeGesture(ctx, s.gestures, kept, in, s.makeThread)
}

func (s *Service) InviteParticipant(ctx context.Context, actor domain.Actor, in InviteParticipantInput) (InviteParticipantResult, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallInviteParticipant, Reason: in.Reason}
	return shared.MakeGesture(ctx, s.gestures, kept, in, s.makeInvitation)
}

func (s *Service) CloseThread(ctx context.Context, actor domain.Actor, in CloseThreadInput) (domain.ThreadDetail, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallCloseThread}
	return shared.MakeGesture(ctx, s.gestures, kept, in, s.makeClose)
}

func (s *Service) ReopenThread(ctx context.Context, actor domain.Actor, in ReopenThreadInput) (domain.ThreadDetail, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallReopenThread, Reason: in.Reason}
	return shared.MakeGesture(ctx, s.gestures, kept, in, s.makeReopen)
}

func (s *Service) CreateWakeup(ctx context.Context, actor domain.Actor, in CreateWakeupInput) (CreateWakeupResult, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallCreateWakeup}
	return shared.MakeGesture(ctx, s.gestures, kept, in, s.makeWakeup)
}

func (s *Service) SendBreadcrumb(ctx context.Context, actor domain.Actor, in SendBreadcrumbInput) (SendBreadcrumbResult, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallSendSignal}
	return shared.MakeGesture(ctx, s.gestures, kept, in, s.makeSignal)
}

func (s *Service) PostMessage(ctx context.Context, actor domain.Actor, in PostMessageInput) (domain.Message, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallPostRequest}
	return shared.MakeGesture(ctx, s.gestures, kept, in, s.makePost)
}

func (s *Service) JoinThread(ctx context.Context, actor domain.Actor, threadID int64, reason string) (InviteParticipantResult, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallJoinThread, Reason: reason}
	return shared.MakeGesture(ctx, s.gestures, kept, threadEntryInput{ThreadID: threadID, Reason: reason}, s.makeEntry)
}

func (s *Service) LeaveThread(ctx context.Context, actor domain.Actor, threadID int64, reason string, confirm bool) (LeaveThreadResult, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallLeaveThread, Reason: reason}
	return shared.MakeGesture(ctx, s.gestures, kept, threadEntryInput{ThreadID: threadID, Reason: reason, Confirm: confirm}, s.makeDeparture)
}

func (s *Service) RemoveParticipant(ctx context.Context, actor domain.Actor, threadID int64, targetRef string) (RemoveParticipantResult, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallRemoveParticipant}
	return shared.MakeGesture(ctx, s.gestures, kept, participantRemovalInput{ThreadID: threadID, AgentRef: targetRef}, s.makeRemoval)
}

func (s *Service) RenameThreadParity(ctx context.Context, actor domain.Actor, thread domain.ThreadSummary, threadID int64, subject string) (RenameThreadParityResult, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallRenameThread, NewName: subject}
	return shared.MakeGesture(ctx, s.gestures, kept, threadRenameInput{Thread: thread, ThreadID: threadID, Subject: subject}, s.makeRename)
}

func (s *Service) makeGoal(ctx context.Context, actor domain.Actor, in threadGoalInput) (domain.ThreadGoalResult, error) {
	return s.applyThreadGoal(ctx, actor, in.ThreadID, in.Goal, false, in.RequireOperable)
}

func (s *Service) repeatRename(ctx context.Context, actor domain.Actor, input threadRenameInput) (RenameThreadParityResult, error) {
	thread, _, err := s.loadAuthorizedThread(ctx, actor, input.ThreadID, false)
	if err != nil {
		return RenameThreadParityResult{}, err
	}
	input.Thread.Subject, input.Thread.State = thread.Subject, thread.State
	input.Thread.OwnerUserID, input.Thread.TeamID = thread.OwnerUserID, thread.TeamID
	return s.makeRename(ctx, actor, input)
}

func (s *Service) RepeatKeptGesture(ctx context.Context, kept domain.KeptGesture) (domain.MadeGesture, error) {
	var made domain.MadeGesture
	var err error
	switch kept.Call {
	case domain.KeptCallCreateThread:
		var opened domain.ThreadDetail
		opened, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makeThread)
		made.ThreadID = opened.ID
	case domain.KeptCallCreateWakeup:
		var planned CreateWakeupResult
		planned, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makeWakeup)
		made.WakeupID = planned.Wakeup.ID
	case domain.KeptCallJoinThread:
		_, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makeEntry)
	case domain.KeptCallInviteParticipant:
		_, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makeInvitation)
	case domain.KeptCallRemoveParticipant:
		_, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makeRemoval)
	case domain.KeptCallLeaveThread:
		_, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makeDeparture)
	case domain.KeptCallCloseThread:
		_, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makeClose)
	case domain.KeptCallReopenThread:
		_, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makeReopen)
	case domain.KeptCallRenameThread:
		_, err = shared.RepeatGesture(ctx, s.gestures, kept, s.repeatRename)
	case domain.KeptCallSetThreadGoal:
		_, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makeGoal)
	case domain.KeptCallSendSignal:
		_, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makeSignal)
	case domain.KeptCallPostRequest:
		_, err = shared.RepeatGesture(ctx, s.gestures, kept, s.makePost)
	case domain.KeptCallLaunchSession:
		err = fmt.Errorf("repeat the kept gesture %s: not a gesture in a thread", kept.Call)
	}
	return made, err
}
