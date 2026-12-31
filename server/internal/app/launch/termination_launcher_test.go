package launch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestCheckTerminationLauncherNamesTheOpenLauncher(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 30, 16, 0, 0, 0, time.UTC)
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{
		37: {Session: domain.Session{ID: 37}, AgentName: "dev", MachineName: "host"},
		38: {Session: domain.Session{ID: 38, EndedAt: &now}, AgentName: "lead", MachineName: "host"},
		39: {Session: domain.Session{ID: 39}, AgentName: "lead-successor", MachineName: "host"},
		40: {Session: domain.Session{ID: 40, EndedAt: &now}, AgentName: "closed", MachineName: "host"},
	}}
	repo := &lot1aOrchRepo{lineages: map[int64][]int64{38: {38, 39}, 39: {38, 39}}}
	svc := newTestService(stubTxManager{}, lot1aStores(repo), lot1aAccountStores(repo), nil, sessions, nil, &recordingEventBus{}, &stubClock{now: now})
	target := domain.SessionDetail{Session: domain.Session{ID: 42}, MachineID: 10, OwnerUserID: 1}
	stranger := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 999}
	const closedGuidance = "is closed or unknown: ask the owner with: odea terminate 42 --ask-human \"<reason>\""

	cases := []struct {
		name      string
		launchers []int64
		wantHas   string
		wantNot   string
	}{
		{"open launcher is named", []int64{37}, "Ask session 37 (dev@host), which launched session 42 and is still open", "is closed or unknown"},
		{"launcher handed off to an open successor", []int64{38}, "Ask session 39 (lead-successor@host), which launched session 42", "Ask session 38"},
		{"closed launcher without successor", []int64{40}, "The session that launched session 42 " + closedGuidance, "Ask session"},
		{"no launcher", nil, "The session that launched session 42 " + closedGuidance, "Ask session"},
		{"the target is never its own launcher", []int64{42}, "The session that launched session 42 " + closedGuidance, "Ask session 42"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.checkTerminationLauncher(ctx, stranger, target, nil, tc.launchers)
			var refusal *domain.Refusal
			if !errors.As(err, &refusal) || refusal == nil {
				t.Fatalf("err = %v, want a not_launcher refusal", err)
			}
			if refusal.Code != domain.CodeNotLauncher {
				t.Fatalf("code = %q, want not_launcher", refusal.Code)
			}
			if !strings.Contains(refusal.WhatToDo, tc.wantHas) {
				t.Errorf("what_to_do = %q, want it to contain %q", refusal.WhatToDo, tc.wantHas)
			}
			if tc.wantNot != "" && strings.Contains(refusal.WhatToDo, tc.wantNot) {
				t.Errorf("what_to_do = %q, must not contain %q", refusal.WhatToDo, tc.wantNot)
			}
		})
	}
}
