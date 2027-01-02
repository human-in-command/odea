package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type stubThreadActionsRepo struct {
	renameInfo  messagingports.ThreadRenameInfo
	renameErr   error
	renamedTo   string
	accessInfo  messagingports.ThreadAccessInfo
	accessErr   error
	updatedAcc  string
	hideTarget  messagingports.MessageHideTarget
	hideErr     error
	updatedHide bool
	archivedAt  *time.Time
	archivedBy  *string
}

func (s *stubThreadActionsRepo) GetThreadRenameInfo(context.Context, int64) (messagingports.ThreadRenameInfo, error) {
	return s.renameInfo, s.renameErr
}
func (s *stubThreadActionsRepo) RenameThreadSubject(_ context.Context, _ int64, subject string) error {
	s.renamedTo = subject
	return nil
}
func (s *stubThreadActionsRepo) GetThreadAccessInfo(context.Context, int64) (messagingports.ThreadAccessInfo, error) {
	return s.accessInfo, s.accessErr
}
func (s *stubThreadActionsRepo) SetThreadAccessMode(_ context.Context, _ int64, access string) error {
	s.updatedAcc = access
	return nil
}
func (s *stubThreadActionsRepo) LoadMessageHideTarget(context.Context, int64, int64) (messagingports.MessageHideTarget, error) {
	return s.hideTarget, s.hideErr
}
func (s *stubThreadActionsRepo) SetMessageHiddenState(_ context.Context, _, _ int64, archivedAt *time.Time, archivedBy *string) error {
	s.updatedHide = true
	s.archivedAt = archivedAt
	s.archivedBy = archivedBy
	return nil
}

func TestRenameThreadParity(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	th := domain.ThreadSummary{ID: 10, Subject: "Old Subject", State: domain.ThreadStateOpen}

	t.Run("rejects non-creator non-mandate session", func(t *testing.T) {
		repo := &stubThreadActionsRepo{renameInfo: messagingports.ThreadRenameInfo{CreatedBy: 99}}
		svc := NewService(nil, Stores{ThreadMetadataActions: repo, MessageHide: repo}, nil, nil, clk)
		sess := domain.Actor{Kind: domain.ActorSession, AgentID: 5}
		_, err := svc.RenameThreadParity(context.Background(), sess, th, 10, "New Subject")
		if !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("got err=%v, want ErrForbidden", err)
		}
	})

	t.Run("renames when creator acts and emits system message", func(t *testing.T) {
		repo := &stubThreadActionsRepo{renameInfo: messagingports.ThreadRenameInfo{Goal: "Ship", CreatedBy: 5}}
		lines := &stubLifecycleLeaveRepo{nextMsgID: 76}
		svc := NewService(stubInlineTx{}, Stores{ThreadMetadataActions: repo, MessageHide: repo, MessageWrites: lines, ThreadWrites: lines}, nil, nil, clk)
		sess := domain.Actor{Kind: domain.ActorSession, AgentID: 5, AgentName: "claude", MachineName: "m"}
		res, err := svc.RenameThreadParity(context.Background(), sess, th, 10, "New Subject")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !res.Renamed || res.Goal != "Ship" || res.SystemMessageID == nil || *res.SystemMessageID != 77 || repo.renamedTo != "New Subject" {
			t.Fatalf("unexpected result: %+v (renamedTo=%q)", res, repo.renamedTo)
		}
	})
}

func TestSetThreadAccessParity(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))

	if acc, err := NormalizeThreadAccessMode("libre"); err != nil || acc != domain.ThreadAccessFree {
		t.Fatalf("NormalizeThreadAccessMode(libre) = (%q, %v)", acc, err)
	}
	if _, err := NormalizeThreadAccessMode("invalid"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("NormalizeThreadAccessMode(invalid) err = %v, want ErrInvalidInput", err)
	}

	repo := &stubThreadActionsRepo{accessInfo: messagingports.ThreadAccessInfo{Scope: "team", Access: "invitation", State: "open", CreatedBy: 5}}
	owned, _ := newThreadStateCase(domain.ThreadStateOpen)
	lines := &stubLifecycleLeaveRepo{nextMsgID: 80}
	svc := NewService(stubInlineTx{}, Stores{
		ThreadMetadataActions: repo,
		MessageHide:           repo,
		ThreadRead:            owned.stores.ThreadRead,
		MessageWrites:         lines,
		ThreadWrites:          lines,
	}, nil, nil, clk)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: caseOwner, UserLogin: "alice@odea"}
	th := domain.ThreadSummary{ID: 10, State: domain.ThreadStateOpen}

	if _, err := svc.SetThreadAccessParity(context.Background(), op, th, 10, domain.ThreadAccessFree); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("team+free err = %v, want ErrConflict", err)
	}

	repo.accessInfo.Scope = "personal"
	res, err := svc.SetThreadAccessParity(context.Background(), op, th, 10, domain.ThreadAccessFree)
	if err != nil || !res.Changed || repo.updatedAcc != domain.ThreadAccessFree {
		t.Fatalf("SetThreadAccessParity() = (%+v, %v, updated=%q)", res, err, repo.updatedAcc)
	}
	if len(lines.createdMessages) != 1 || lines.createdMessages[0].Event != string(domain.EventKindAccessChanged) {
		t.Fatalf("createdMessages = %+v, want 1 access_changed system message", lines.createdMessages)
	}
}

func TestBuildThreadGoalEventAction(t *testing.T) {
	t.Parallel()
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice@odea"}
	cases := []struct {
		name     string
		decision domain.GoalUpdateDecision
		want     domain.GoalAction
	}{
		{"set", domain.GoalUpdateDecision{TargetGoal: "Ship v1"}, domain.GoalActionSet},
		{"replace", domain.GoalUpdateDecision{TargetGoal: "Ship v2", OldGoal: "Ship v1"}, domain.GoalActionReplace},
		{"confirm", domain.GoalUpdateDecision{TargetGoal: "Ship v2", OldGoal: "Ship v2", Confirmed: true}, domain.GoalActionConfirm},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, raw, err := buildThreadGoalEvent(operator, tc.decision, "alice@odea")
			if err != nil {
				t.Fatalf("buildThreadGoalEvent: %v", err)
			}
			var decoded domain.GoalEvent
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if decoded.Action != tc.want {
				t.Fatalf("action = %q, want %q", decoded.Action, tc.want)
			}
		})
	}
}

func TestSetMessageHiddenParity(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	ownerID := int64(1)
	th := domain.ThreadSummary{ID: 10, State: domain.ThreadStateOpen, OwnerUserID: &ownerID}

	t.Run("refuses system lines", func(t *testing.T) {
		repo := &stubThreadActionsRepo{hideTarget: messagingports.MessageHideTarget{Kind: "system"}}
		svc := NewService(nil, Stores{ThreadMetadataActions: repo, MessageHide: repo}, nil, nil, clk)
		op := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
		_, err := svc.SetMessageHiddenParity(context.Background(), op, th, 10, 50, true)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.RefusalCode("system_line") {
			t.Fatalf("got err=%v, want system_line", err)
		}
	})

	t.Run("hides and stays idempotent", func(t *testing.T) {
		ag := int64(9)
		repo := &stubThreadActionsRepo{hideTarget: messagingports.MessageHideTarget{Kind: "message", AuthorAgent: &ag}}
		svc := NewService(nil, Stores{ThreadMetadataActions: repo, MessageHide: repo}, nil, nil, clk)
		op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "louis"}
		res, err := svc.SetMessageHiddenParity(context.Background(), op, th, 10, 50, true)
		if err != nil || !res.Changed || !repo.updatedHide || res.Target.ArchivedAt == nil {
			t.Fatalf("hide = (%+v, %v)", res, err)
		}
		repo.hideTarget.ArchivedAt = res.Target.ArchivedAt
		repo.updatedHide = false
		again, err := svc.SetMessageHiddenParity(context.Background(), op, th, 10, 50, true)
		if err != nil || again.Changed || repo.updatedHide {
			t.Fatalf("second hide = (%+v, %v)", again, err)
		}
	})
}

func TestAnAgreedRenameChecksTheAccessAgain(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		present []int64
		isMade  bool
	}{
		"still in the thread": {present: []int64{5}, isMade: true},
		"no longer in it":     {},
	} {
		t.Run(name, func(t *testing.T) {
			owner := int64(3)
			names := &stubThreadActionsRepo{renameInfo: messagingports.ThreadRenameInfo{CreatedBy: 5}}
			thread := newStubEntryReceiptRepo(domain.Thread{ID: 10, Subject: "Old", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner, Access: domain.ThreadAccessInvitation})
			for _, agentID := range tc.present {
				thread.participants = append(thread.participants, domain.ThreadParticipant{ThreadID: 10, AgentID: agentID})
			}
			svc := newEntryReceiptTestService(thread, time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
			svc.stores.ThreadMetadataActions = names
			kept := domain.KeptGesture{
				Asker: domain.Actor{Kind: domain.ActorSession, UserID: owner, AgentID: 5, SessionID: 50, AgentName: "claude", MachineName: "m"},
				Call:  domain.KeptCallRenameThread, Input: []byte(`{"ThreadID":10,"Subject":"Autumn"}`),
			}
			_, err := svc.RepeatKeptGesture(context.Background(), kept)
			if (err == nil) != tc.isMade || (names.renamedTo == "Autumn") != tc.isMade {
				t.Errorf("renamed to %q, %v", names.renamedTo, err)
			}
		})
	}
}

type keepingRule struct {
	entryRule
	kept []domain.KeptGesture
}

func (rule *keepingRule) ObserveGesture(context.Context, domain.AskedGesture) error {
	return &domain.StoppedGesture{Refusal: domain.Conflict(apiv3.CodeStructureAgreement, "Not foreseen.", "Wait."), Needed: &domain.NeededAgreement{}}
}

func (rule *keepingRule) StopGesture(_ context.Context, stopped *domain.StoppedGesture, kept domain.KeptGesture) error {
	rule.kept = append(rule.kept, kept)
	return stopped.Refusal
}

func TestTheSameRenameIsTheSameGestureAfterAMessage(t *testing.T) {
	t.Parallel()
	rule := &keepingRule{}
	svc := NewService(stubInlineTx{}, Stores{ThreadMetadataActions: &stubThreadActionsRepo{renameInfo: messagingports.ThreadRenameInfo{CreatedBy: 5}}}, nil, nil, ports.NewFakeClock(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)))
	svc.SetGestureObserver(rule)
	asker := domain.Actor{Kind: domain.ActorSession, AgentID: 5, AgentName: "claude", MachineName: "m"}
	var agreements []domain.CrewAgreement
	for _, asked := range []struct {
		last    int64
		subject string
	}{{100, "Autumn"}, {101, "Autumn"}, {101, "Winter"}} {
		thread := domain.ThreadSummary{ID: 10, Subject: "Old", State: domain.ThreadStateOpen, LastMessageID: &asked.last}
		if _, err := svc.RenameThreadParity(t.Context(), asker, thread, 10, asked.subject); err == nil {
			t.Fatal("the rename does not wait")
		}
		request, err := rule.kept[len(rule.kept)-1].Stored()
		if err != nil {
			t.Fatal(err)
		}
		agreements = append(agreements, domain.CrewAgreement{Request: request})
	}
	if !agreements[0].IsSameAs(agreements[1]) || agreements[1].IsSameAs(agreements[2]) {
		t.Errorf("kept gestures = %+v", agreements)
	}
}
