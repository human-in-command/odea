package messaging

import (
	"context"
	"errors"
	"strings"
	"testing"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

func outsideFixture() *Service {
	owner, team := int64(1), int64(5)
	threads := map[int64]domain.Thread{
		20: {ID: 20, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner, Access: domain.ThreadAccessInvitation},
		21: {ID: 21, State: domain.ThreadStateOpen, Scope: domain.ThreadScopeTeam, TeamID: &team, TeamVisibility: "team", Access: domain.ThreadAccessFree},
		22: {ID: 22, State: domain.ThreadStateOpen, Scope: domain.ThreadScopeTeam, TeamID: &team, TeamVisibility: "participants", Access: domain.ThreadAccessFree},
	}
	return newReadAccessService(readAccessThreads{threads: threads}, readAccessParticipants{})
}

func TestOutsideThreadRefusal(t *testing.T) {
	t.Parallel()
	owner := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 7, SessionID: 70}
	stranger := domain.Actor{Kind: domain.ActorSession, UserID: 2, AgentID: 7, SessionID: 70}
	cases := []struct {
		name    string
		actor   domain.Actor
		thread  int64
		code    apiv3.RefusalCode
		command string
	}{
		{"owner of the thread", owner, 20, apiv3.CodeNotParticipant, "`odea request-join 20 "},
		{"admitted team member", owner, 21, apiv3.CodeNotParticipant, "`odea join 21 "},
		{"another owner", stranger, 20, apiv3.CodeNotFound, ""},
		{"thread for participants", owner, 22, apiv3.CodeNotFound, ""},
		{"unknown thread", owner, 99, apiv3.CodeNotFound, ""},
	}
	svc := outsideFixture()
	for _, tc := range cases {
		mandate, err := svc.mandateOutsideRefusal(context.Background(), tc.actor, tc.thread)
		if err == nil {
			err = checkMandateAllowed(mandate, tc.actor, tc.thread, messagingports.ThreadMandateLockRow{})
		}
		_, _, read := svc.loadAuthorizedThread(context.Background(), tc.actor, tc.thread, false)
		for path, got := range map[string]error{"mandate": err, "read": read} {
			var ref *domain.Refusal
			if !errors.As(got, &ref) || ref.Code != tc.code || !strings.Contains(ref.WhatToDo, tc.command) {
				t.Errorf("%s, %s: got %v, want %s with %q", tc.name, path, got, tc.code, tc.command)
			}
		}
	}
}
