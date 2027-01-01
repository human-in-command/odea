package handoff

import (
	"context"
	"errors"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestHandoffNeverConfirmsAMajorThatAppearedAfterTheRequest(t *testing.T) {
	for _, kind := range []domain.ActorKind{domain.ActorOperator, domain.ActorSession} {
		svc, repo := consentHandoffEnv("")
		repo.installations[0].UntestedMajor = true
		err := depositNote(svc, kind)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeUntestedMajorVersion || !strings.Contains(ref.WhatToDo, "stores nothing") {
			t.Fatalf("%s: err = %v", kind, err)
		}
		if note := repo.handoffs[501]; len(repo.createdActions) != 0 || note.State != domain.HandoffStateNote || note.HandoffNote != "" {
			t.Errorf("%s: a refused deposit wrote: %+v %+v", kind, repo.createdActions, note)
		}
	}

	svc, repo := consentHandoffEnv("")
	repo.installations[0].UntestedMajor = true
	rescued, err := svc.RescueExpiredHandoff(context.Background(), 7)
	var ref *domain.Refusal
	if rescued || !errors.As(err, &ref) || ref.Code != apiv3.CodeUntestedMajorVersion || len(repo.createdActions) != 0 {
		t.Fatalf("rescued=%v err=%v actions=%d", rescued, err, len(repo.createdActions))
	}
}
