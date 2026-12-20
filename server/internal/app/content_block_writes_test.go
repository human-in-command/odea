package app

import (
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func TestRequeuedBlockStatusReadsLegacyKey(t *testing.T) {
	t.Parallel()
	redo, legacy, kept := "to_redo", "a_refaire", "kept"
	for _, in := range []*string{&redo, &legacy} {
		if got := requeuedBlockStatus(in); got == nil || *got != "to_review" {
			t.Fatalf("status %q must be requeued, got %v", *in, got)
		}
	}
	if got := requeuedBlockStatus(&kept); got != &kept {
		t.Fatalf("a kept block must keep its status, got %v", got)
	}
	if got := requeuedBlockStatus(nil); got != nil {
		t.Fatalf("nil must stay nil, got %v", got)
	}
}

func TestCheckProposalAcceptableOrder(t *testing.T) {
	t.Parallel()
	archived := time.Now()
	target := ports.ProposalAcceptTarget{BlockOwner: 3, State: "open", BlockVersion: 2, VersionBase: 2}
	session := domain.Actor{Kind: domain.ActorSession}
	if err := checkProposalAcceptable(session, 4, target); !isRefusalStatus(err, 403) {
		t.Fatalf("a non-owner session must be refused, got %v", err)
	}
	if err := checkProposalAcceptable(session, 3, target); err != nil {
		t.Fatalf("the owner must be accepted, got %v", err)
	}
	target.State = "accepted"
	if err := checkProposalAcceptable(domain.Actor{Kind: domain.ActorOperator}, 9, target); !isRefusalStatus(err, 409) {
		t.Fatalf("a closed proposal must conflict, got %v", err)
	}
	target.State, target.BlockArchive = "open", &archived
	if err := checkProposalAcceptable(domain.Actor{Kind: domain.ActorOperator}, 9, target); !isRefusalStatus(err, 409) {
		t.Fatalf("an archived block must conflict, got %v", err)
	}
}

func TestPlanCorrectionEditAndArchive(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	old, redo := "old", "to_redo"
	st := ports.BlockCorrectionState{Type: string(domain.BlockTypeText), Content: &old, Status: &redo}
	run := correctionRun{operation: "edit", now: now, humanAgentID: 7}
	text := "new\r\ntext"
	plan, err := planCorrection(st, run, &text, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.newContent == nil || *plan.newContent != "new\ntext" || plan.newStatus == nil || *plan.newStatus != "to_review" {
		t.Fatalf("unexpected edit plan: %+v", plan)
	}
	empty := " "
	if _, err := planCorrection(st, run, &empty, nil); !isRefusalStatus(err, 400) && !isRefusalStatus(err, 422) {
		t.Fatalf("an empty content must be refused, got %v", err)
	}
	run.operation = "archive"
	plan, err = planCorrection(st, run, &text, nil)
	if err != nil || plan.newArchAt == nil || *plan.newArchBy != 7 || plan.content != nil {
		t.Fatalf("unexpected archive plan: %+v (err=%v)", plan, err)
	}
}

func isRefusalStatus(err error, status int) bool {
	var ref *domain.Refusal
	return errors.As(err, &ref) && ref.Status == status
}
