package messaging

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

func wakeupAuthorParticipants(ownerID, sessID int64) []domain.ThreadParticipant {
	return []domain.ThreadParticipant{{ID: 1, ThreadID: 100, AgentID: 11, SessionID: &sessID, Role: string(domain.ParticipantRoleCreator), OwnerUserID: ownerID, AgentName: "a", MachineName: "m", SessionCode: "c1"}}
}

func TestDeleteWakeupAuthorByThreadKind(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	sessID := int64(42)
	for _, team := range []bool{false, true} {
		thread := domain.Thread{ID: 100, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID, CreatedBy: 11}
		if team {
			tid := int64(9)
			thread.TeamID = &tid
			thread.Scope = domain.ThreadScopeTeam
		}
		repo := &stubLifecycleLeaveRepo{thread: thread, participants: wakeupAuthorParticipants(ownerID, sessID)}
		svc := newLifecycleLeaveTestService(repo, now)
		svc.stores.Availability = readAccessAvailability{}
		actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: sessID, AgentName: "a", MachineName: "m", SessionCode: "c1"}
		if _, err := svc.DeleteWakeup(context.Background(), actor, 100, 1); err != nil {
			t.Fatalf("DeleteWakeup: %v", err)
		}
		if len(repo.createdMessages) != 1 {
			t.Fatalf("createdMessages len = %d, want 1", len(repo.createdMessages))
		}
		msg := repo.createdMessages[0]
		if team {
			if msg.Content != "Wakeup #1 withdrawn." {
				t.Fatalf("team content = %q, want %q", msg.Content, "Wakeup #1 withdrawn.")
			}
		} else {
			if msg.Content != "Wakeup #1 withdrawn by a@m." {
				t.Fatalf("personal content = %q, want %q", msg.Content, "Wakeup #1 withdrawn by a@m.")
			}
		}
	}
}

func TestListWakeupsWithdrawnByByThreadKind(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	sessID := int64(42)
	for _, team := range []bool{false, true} {
		thread := domain.Thread{ID: 100, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID, CreatedBy: 11}
		if team {
			tid := int64(9)
			thread.TeamID = &tid
			thread.Scope = domain.ThreadScopeTeam
		}
		repo := &stubLifecycleLeaveRepo{thread: thread, participants: wakeupAuthorParticipants(ownerID, sessID), listedWakeups: []domain.Wakeup{{Number: 1, State: string(domain.WakeupStateWithdrawn), WithdrawnByName: "a", WithdrawnByMachine: "m"}}}
		svc := newLifecycleLeaveTestService(repo, now)
		svc.stores.Availability = readAccessAvailability{}
		actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: sessID, AgentName: "a", MachineName: "m", SessionCode: "c1"}
		items, err := svc.ListWakeups(context.Background(), actor, 100, true)
		if err != nil {
			t.Fatalf("ListWakeups: %v", err)
		}
		if len(items) != 1 {
			t.Fatalf("items len = %d, want 1", len(items))
		}
		if team {
			if items[0].WithdrawnByName != "" || items[0].WithdrawnByMachine != "" {
				t.Fatalf("team withdrawn by = %q@%q, want empty", items[0].WithdrawnByName, items[0].WithdrawnByMachine)
			}
		} else {
			if items[0].WithdrawnByName != "a" {
				t.Fatalf("personal withdrawn by = %q, want a", items[0].WithdrawnByName)
			}
		}
	}
}

func TestCloseThreadWakeupStopAuthorByThreadKind(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	sessID := int64(42)
	for _, team := range []bool{false, true} {
		thread := domain.Thread{ID: 100, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID, CreatedBy: 11}
		if team {
			tid := int64(9)
			thread.TeamID = &tid
			thread.Scope = domain.ThreadScopeTeam
		}
		repo := &stubLifecycleLeaveRepo{thread: thread, participants: wakeupAuthorParticipants(ownerID, sessID), stoppedWakeups: []int{1}}
		svc := newLifecycleLeaveTestService(repo, now)
		svc.stores.Availability = readAccessAvailability{}
		actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: sessID, AgentName: "a", MachineName: "m", SessionCode: "c1"}
		if _, err := svc.CloseThread(context.Background(), actor, CloseThreadInput{ThreadID: 100, Conclusion: "Done"}); err != nil {
			t.Fatalf("CloseThread (team=%v): %v", team, err)
		}
		if len(repo.createdMessages) == 0 {
			t.Fatalf("no message created (team=%v)", team)
		}
		stop := repo.createdMessages[0]
		if named := strings.Contains(string(stop.EventData), "a@m"); named == team {
			t.Fatalf("team=%v, wake stop data = %s", team, stop.EventData)
		}
	}
}

func TestCreateWakeupLineAuthorByThreadKind(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	sessID := int64(42)
	for _, team := range []bool{false, true} {
		thread := domain.Thread{ID: 100, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID, CreatedBy: 11}
		want := "Wakeup #1 scheduled for 2026-12-21T11:00:00Z by a@m."
		if team {
			tid := int64(9)
			thread.TeamID = &tid
			thread.Scope = domain.ThreadScopeTeam
			want = "Wakeup #1 scheduled for 2026-12-21T11:00:00Z."
		}
		repo := &stubLifecycleLeaveRepo{thread: thread, participants: wakeupAuthorParticipants(ownerID, sessID)}
		svc := newLifecycleLeaveTestService(repo, now)
		svc.stores.Availability = readAccessAvailability{}
		actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: sessID, AgentName: "a", MachineName: "m", SessionCode: "c1"}
		if _, err := svc.CreateWakeup(context.Background(), actor, CreateWakeupInput{ThreadID: 100, Body: "ping", In: "1h"}); err != nil {
			t.Fatalf("CreateWakeup (team=%v): %v", team, err)
		}
		if len(repo.createdMessages) != 1 {
			t.Fatalf("createdMessages len = %d, want 1", len(repo.createdMessages))
		}
		msg := repo.createdMessages[0]
		if msg.Content != want {
			t.Fatalf("team=%v content = %q, want %q", team, msg.Content, want)
		}
		if !strings.Contains(string(msg.EventData), "a@m") {
			t.Fatalf("team=%v data lost its actor: %s", team, msg.EventData)
		}
	}
}

func TestRenameThreadLineAuthorByThreadKind(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))
	for _, team := range []bool{false, true} {
		th := domain.ThreadSummary{ID: 10, Subject: "Old", State: domain.ThreadStateOpen}
		want := `Thread renamed to "New" by a@m.`
		if team {
			tid := int64(9)
			th.TeamID = &tid
			want = `Thread renamed to "New".`
		}
		repo := &stubThreadActionsRepo{renameInfo: messagingports.ThreadRenameInfo{CreatedBy: 5}}
		lines := &stubLifecycleLeaveRepo{}
		svc := NewService(stubInlineTx{}, Stores{ThreadMetadataActions: repo, MessageHide: repo, MessageWrites: lines, ThreadWrites: lines}, nil, nil, clk)
		sess := domain.Actor{Kind: domain.ActorSession, AgentID: 5, AgentName: "a", MachineName: "m"}
		if _, err := svc.RenameThreadParity(context.Background(), sess, th, 10, "New"); err != nil {
			t.Fatalf("RenameThreadParity (team=%v): %v", team, err)
		}
		line := lines.createdMessages[0]
		if line.Content != want {
			t.Fatalf("team=%v content = %q, want %q", team, line.Content, want)
		}
		if !strings.Contains(string(line.EventData), "a@m") {
			t.Fatalf("team=%v data lost its actor: %s", team, line.EventData)
		}
	}
}
