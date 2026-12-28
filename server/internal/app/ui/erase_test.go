package ui

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIEraseRepo struct {
	participantFound bool
	agentID          int64
	signer           string

	docFound bool
	docTitle string
	notices  []uiports.ErasedAttachedNotice
	docCall  uiports.EraseDocumentParams

	attFound bool
	attRow   uiports.EraseAttachmentRow
	markCall uiports.MarkAttachmentErasedParams
	markErr  error
	marked   bool

	msgFound  bool
	msgSystem bool
	msgResult uiports.EraseMessageResult
	msgCall   uiports.EraseMessageParams
}

var _ uiports.UIEraseRepository = (*stubUIEraseRepo)(nil)

func (s *stubUIEraseRepo) FindParticipatingHumanForErase(context.Context, int64, int64) (int64, string, error) {
	if !s.participantFound {
		return 0, "", domain.ErrNotFound
	}
	return s.agentID, s.signer, nil
}

func (s *stubUIEraseRepo) EraseDocumentTx(_ context.Context, p uiports.EraseDocumentParams) (uiports.EraseDocumentResult, error) {
	s.docCall = p
	if !s.docFound {
		return uiports.EraseDocumentResult{}, domain.ErrNotFound
	}
	return uiports.EraseDocumentResult{Title: s.docTitle, AttachedNotices: s.notices}, nil
}

func (s *stubUIEraseRepo) LoadAttachmentForErase(context.Context, int64, int64) (uiports.EraseAttachmentRow, error) {
	if !s.attFound {
		return uiports.EraseAttachmentRow{}, domain.ErrNotFound
	}
	return s.attRow, nil
}

func (s *stubUIEraseRepo) MarkAttachmentErasedTx(ctx context.Context, params uiports.MarkAttachmentErasedParams) error {
	s.markCall = params
	if s.markErr != nil {
		return s.markErr
	}
	if params.BeforeCommit != nil {
		if err := params.BeforeCommit(ctx); err != nil {
			return err
		}
	}
	s.marked = true
	return nil
}

func (s *stubUIEraseRepo) EraseMessageTx(_ context.Context, p uiports.EraseMessageParams) (uiports.EraseMessageResult, error) {
	s.msgCall = p
	if !s.msgFound {
		return uiports.EraseMessageResult{}, domain.ErrNotFound
	}
	if s.msgSystem {
		return uiports.EraseMessageResult{}, domain.ErrConflict
	}
	return s.msgResult, nil
}

func TestUIEraseGuardrails(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}
	openThread := domain.ThreadSummary{ID: 10, Subject: "Test", State: domain.ThreadStateOpen}
	archivedThread := domain.ThreadSummary{ID: 10, Subject: "Test", State: domain.ThreadStateArchived}

	svc := NewService(Stores{Erase: &stubUIEraseRepo{participantFound: false}}, ports.NewFakeClock(now), "test")

	if _, err := svc.ValidateEraseReason("   "); err == nil {
		t.Fatal("expected empty reason error")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}

	tooLong := strings.Repeat("a", maxEraseReasonRunes+1)
	if _, err := svc.ValidateEraseReason(tooLong); err == nil {
		t.Fatal("expected too-long reason error")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}

	if _, _, err := svc.VerifyParticipatingHumanForErase(context.Background(), alice, archivedThread); err == nil {
		t.Fatal("expected archived thread error")
	} else {
		assertRefusalStatus(t, err, http.StatusConflict)
	}

	if _, _, err := svc.VerifyParticipatingHumanForErase(context.Background(), alice, openThread); err == nil {
		t.Fatal("expected non-participant error")
	} else {
		assertRefusalStatus(t, err, http.StatusForbidden)
	}
}

func TestUIEraseNotFoundAndSystemLine(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}
	openThread := domain.ThreadSummary{ID: 10, Subject: "Test", State: domain.ThreadStateOpen}

	repo := &stubUIEraseRepo{participantFound: true, agentID: 2, signer: "alice@host", msgFound: true, msgSystem: true}
	svc := NewService(Stores{Erase: repo}, ports.NewFakeClock(now), "test")

	_, err := svc.EraseDocument(context.Background(), alice, openThread, 42, "cleanup")
	assertRefusalStatus(t, err, http.StatusNotFound)

	_, err = svc.EraseAttachment(context.Background(), alice, openThread, 42, "cleanup", nil)
	assertRefusalStatus(t, err, http.StatusNotFound)

	_, err = svc.EraseMessage(context.Background(), alice, openThread, 42, "cleanup")
	assertRefusalStatus(t, err, http.StatusConflict)

	repo.msgFound = false
	_, err = svc.EraseMessage(context.Background(), alice, openThread, 42, "cleanup")
	assertRefusalStatus(t, err, http.StatusNotFound)
}

func TestUIEraseHappyPaths(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}
	openThread := domain.ThreadSummary{ID: 10, Subject: "Test", State: domain.ThreadStateOpen}
	msgID := int64(50)

	repo := &stubUIEraseRepo{
		participantFound: true,
		agentID:          2,
		signer:           "alice@host",
		docFound:         true,
		docTitle:         "Spec",
		notices:          []uiports.ErasedAttachedNotice{{ThreadID: 20, MessageID: 55}},
		attFound:         true,
		attRow:           uiports.EraseAttachmentRow{Name: "notes.txt", ObjectKey: "obj/1", MessageID: &msgID, SHA256Hex: "abcd"},
		msgFound:         true,
		msgResult:        uiports.EraseMessageResult{ID: 50, ThreadID: 10, Kind: "message", CreatedAt: now},
	}
	svc := NewService(Stores{Erase: repo}, ports.NewFakeClock(now), "test")

	docOut, err := svc.EraseDocument(context.Background(), alice, openThread, 42, "  obsolete  ")
	if err != nil {
		t.Fatalf("EraseDocument: %v", err)
	}
	if docOut.Title != "Spec" || len(docOut.AttachedNotices) != 1 || repo.docCall.Reason != "obsolete" {
		t.Fatalf("unexpected doc erase result: %+v (call=%+v)", docOut, repo.docCall)
	}

	attOut, err := svc.EraseAttachment(context.Background(), alice, openThread, 7, "remove", func(context.Context, string) error { return nil })
	if err != nil {
		t.Fatalf("EraseAttachment: %v", err)
	}
	if !attOut.FileRemoved || attOut.Name != "notes.txt" || !repo.marked {
		t.Fatalf("unexpected attachment erase result: %+v", attOut)
	}
	if repo.markCall.AttachmentID != 7 || repo.markCall.Signer != "alice@host" || !repo.markCall.Now.Equal(now) {
		t.Fatalf("unexpected mark attachment call: %+v", repo.markCall)
	}

	msgRes, err := svc.EraseMessage(context.Background(), alice, openThread, 50, "typo")
	if err != nil {
		t.Fatalf("EraseMessage: %v", err)
	}
	if msgRes.ID != 50 || repo.msgCall.Reason != "typo" {
		t.Fatalf("unexpected message erase result: %+v (call=%+v)", msgRes, repo.msgCall)
	}
}

func TestEraseAttachmentLeavesNothingHalfDone(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}
	thread := domain.ThreadSummary{ID: 10, State: domain.ThreadStateOpen}
	failure := errors.New("write failed")
	tests := []struct {
		name        string
		markErr     error
		removeErr   error
		wantRemoved int
	}{
		{name: "the rows are refused: the blob stays", markErr: failure},
		{name: "the blob cannot be removed: the rows stay", removeErr: failure, wantRemoved: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := &stubUIEraseRepo{
				participantFound: true, agentID: 2, signer: "alice@host", attFound: true,
				attRow:  uiports.EraseAttachmentRow{Name: "notes.txt", ObjectKey: "obj/1"},
				markErr: tt.markErr,
			}
			svc := NewService(Stores{Erase: repo}, ports.NewFakeClock(now), "test")
			removed := 0
			out, err := svc.EraseAttachment(context.Background(), alice, thread, 7, "remove", func(context.Context, string) error {
				removed++
				return tt.removeErr
			})
			if !errors.Is(err, failure) {
				t.Fatalf("EraseAttachment error = %v, want %v", err, failure)
			}
			if repo.marked || removed != tt.wantRemoved || out.FileRemoved {
				t.Fatalf("marked=%v removed=%d out=%+v", repo.marked, removed, out)
			}
		})
	}
}
