package ui

import (
	"context"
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

func (s *stubUIEraseRepo) MarkAttachmentErasedTx(_ context.Context, p uiports.MarkAttachmentErasedParams) error {
	s.markCall = p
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

	_, err = svc.PrepareAttachmentErase(context.Background(), alice, openThread, 42, "cleanup")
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

	prep, err := svc.PrepareAttachmentErase(context.Background(), alice, openThread, 7, "remove")
	if err != nil {
		t.Fatalf("PrepareAttachmentErase: %v", err)
	}
	if err := svc.CompleteAttachmentErase(context.Background(), prep); err != nil {
		t.Fatalf("CompleteAttachmentErase: %v", err)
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
