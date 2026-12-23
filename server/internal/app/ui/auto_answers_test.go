package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type autoAnswerQuestions struct {
	uiports.UIQuestionsRepository
	state string
}

func (q autoAnswerQuestions) GetUIQuestionForAction(context.Context, int64, int64) (uiports.UIQuestionActionRow, error) {
	return uiports.UIQuestionActionRow{ThreadID: 3, ThreadState: q.state, Kind: "request", RawOptions: []byte(`["yes","no"]`)}, nil
}

func (q autoAnswerQuestions) ResolveHumanRecipientForRequest(context.Context, int64, int64) (int64, string, error) {
	return 4, "person@odea", nil
}

type autoAnswerStore struct {
	uiports.AutoAnswerRepository
	status    apiv3.AutoAnswerStatus
	corrected []uiports.CorrectAutoAnswerParams
}

func (s *autoAnswerStore) GetAutoAnswerRecord(context.Context, int64) (domain.AutoAnswerRecord, error) {
	return domain.AutoAnswerRecord{Status: s.status, Option: 0}, nil
}

func (s *autoAnswerStore) CorrectAutoAnswerTx(_ context.Context, p uiports.CorrectAutoAnswerParams) (int64, bool, error) {
	s.status = apiv3.AutoAnswerStatusCorrected
	s.corrected = append(s.corrected, p)
	return 12, true, nil
}

func autoAnswerService(state string, store *autoAnswerStore) *Service {
	return NewService(Stores{Questions: autoAnswerQuestions{state: state}, AutoAnswers: store},
		ports.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)), "test")
}

func TestAutoAnswerGesturesRefuseAnAgentAndAGuest(t *testing.T) {
	svc := autoAnswerService("open", &autoAnswerStore{status: apiv3.AutoAnswerStatusSent})
	ctx := context.Background()
	for name, actor := range map[string]domain.Actor{
		"agent": {Kind: domain.ActorSession, UserID: 7, AgentID: 1, SessionID: 2},
		"guest": {Kind: domain.ActorGateway, GatewayID: 5, GatewayThreadID: 3},
	} {
		_, readErr := svc.AutoAnswerSettings(ctx, actor)
		_, holdErr := svc.HoldUIQuestion(ctx, actor, 9)
		_, factsErr := svc.AutoAnswerCorrectionFacts(ctx, actor, 9)
		_, correctErr := svc.CorrectAutoAnswer(ctx, actor, 9, apiv3.AutoAnswerCorrectionRequest{Body: "no"})
		for gesture, err := range map[string]error{
			"read threshold": readErr,
			"set threshold":  svc.SetAutoAnswerThreshold(ctx, actor, apiv3.AutoAnswerThresholdFrom80),
			"hold":           holdErr,
			"facts":          factsErr,
			"correct":        correctErr,
		} {
			var ref *domain.Refusal
			if !errors.As(err, &ref) || ref.Code != apiv3.CodeNotOperator {
				t.Errorf("%s, %s: got %v", name, gesture, err)
			}
		}
	}
}

func TestCorrectAutoAnswerOncePerCard(t *testing.T) {
	ctx := context.Background()
	human := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	store := &autoAnswerStore{status: apiv3.AutoAnswerStatusSent}
	svc := autoAnswerService("open", store)

	if _, err := svc.CorrectAutoAnswer(ctx, human, 9, apiv3.AutoAnswerCorrectionRequest{Options: []int{0}}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("same option without text: got %v", err)
	}
	res, err := svc.CorrectAutoAnswer(ctx, human, 9, apiv3.AutoAnswerCorrectionRequest{Options: []int{1}})
	if err != nil || res.MessageID != 12 {
		t.Fatalf("correct: %+v, %v", res, err)
	}
	got := store.corrected[0].MessageContent
	if !strings.Contains(got, `The answer "yes" was sent automatically`) || !strings.Contains(got, `The right answer is: "no".`) {
		t.Fatalf("agent message = %q", got)
	}
	if _, err := svc.CorrectAutoAnswer(ctx, human, 9, apiv3.AutoAnswerCorrectionRequest{Body: "again"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second correction: got %v", err)
	}
}

func TestCorrectAutoAnswerRefusedInAClosedThread(t *testing.T) {
	store := &autoAnswerStore{status: apiv3.AutoAnswerStatusSent}
	_, err := autoAnswerService("closed", store).CorrectAutoAnswer(context.Background(),
		domain.Actor{Kind: domain.ActorOperator, UserID: 7}, 9, apiv3.AutoAnswerCorrectionRequest{Options: []int{1}})
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Code != apiv3.CodeThreadClosed || !strings.Contains(ref.WhatToDo, "Reopen") || len(store.corrected) != 0 {
		t.Fatalf("got %v", err)
	}
}

// correctionFactsStore is a card already answered: it has no open wait, so the
// open facts are empty, and the settings are read for the signed-in person.
type correctionFactsStore struct {
	*autoAnswerStore
	settingsFor int64
}

func (s *correctionFactsStore) LoadAutoAnswerFacts(context.Context, []int64) (map[int64]domain.AutoAnswerFacts, error) {
	return map[int64]domain.AutoAnswerFacts{}, nil
}

func (s *correctionFactsStore) LoadAutoAnswerCorrectionFacts(_ context.Context, requestID int64, _ domain.AutoAnswerRecord) (apiv3.AutoAnswerCorrectionFacts, error) {
	return apiv3.AutoAnswerCorrectionFacts{RequestID: requestID, Status: apiv3.AutoAnswerStatusSent}, nil
}

func (s *correctionFactsStore) LoadAutoAnswerSettings(_ context.Context, _, userID int64) (domain.AutoAnswerFacts, error) {
	s.settingsFor = userID
	projectID := int64(5)
	project := domain.AutoAnswerSetting{Threshold: apiv3.AutoAnswerThresholdFrom80}
	return domain.AutoAnswerFacts{
		Global:    domain.AutoAnswerSetting{Threshold: apiv3.AutoAnswerThresholdFrom95},
		ProjectID: &projectID,
		Project:   &project,
	}, nil
}

// A correction of an answer that already left still offers what governed it: the
// settings come from the signed-in person and the card's project, not from the
// card's open wait.
func TestAutoAnswerCorrectionFactsOfASentAnswerKeepTheProject(t *testing.T) {
	store := &correctionFactsStore{autoAnswerStore: &autoAnswerStore{status: apiv3.AutoAnswerStatusSent}}
	svc := NewService(Stores{Questions: autoAnswerQuestions{state: "open"}, AutoAnswers: store},
		ports.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)), "test")
	res, err := svc.AutoAnswerCorrectionFacts(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 7}, 9)
	if err != nil {
		t.Fatalf("facts: %v", err)
	}
	if store.settingsFor != 7 {
		t.Fatalf("settings read for user %d, want the signed-in person 7", store.settingsFor)
	}
	if res.Threshold != apiv3.AutoAnswerThresholdFrom80 || res.ThresholdScope != apiv3.AutoAnswerScopeProject {
		t.Fatalf("governing = (%q, %q), want the project's from_80", res.Threshold, res.ThresholdScope)
	}
	if res.ProjectID == nil || *res.ProjectID != 5 {
		t.Fatalf("project = %v, want 5", res.ProjectID)
	}
}
