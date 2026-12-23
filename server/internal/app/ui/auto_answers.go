package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// CorrectAutoAnswerResult is a written correction.
type CorrectAutoAnswerResult struct {
	RequestID int64
	ThreadID  int64
	MessageID int64
}

// requireHumanActor keeps the automatic answer settings and gestures to the
// signed-in person: never an agent, a machine or a guest.
func requireHumanActor(actor domain.Actor) error {
	if actor.Kind == domain.ActorOperator && actor.UserID > 0 {
		return nil
	}
	return domain.Forbidden(apiv3.CodeNotOperator,
		"Human interface authentication is required for this endpoint.",
		"Authenticate with an interface session cookie.")
}

// AutoAnswerSettings returns the global threshold with its figures.
func (s *Service) AutoAnswerSettings(ctx context.Context, actor domain.Actor) (apiv3.AutoAnswerSettingsResponse, error) {
	out := apiv3.AutoAnswerSettingsResponse{Figures: []apiv3.AutoAnswerFigures{}}
	if err := requireHumanActor(actor); err != nil {
		return out, err
	}
	setting, err := s.stores.AutoAnswerSettings.GetAutoAnswerThreshold(ctx, actor.UserID)
	if err != nil {
		return out, err
	}
	out.Setting.Threshold = setting.Threshold
	if !setting.SetAt.IsZero() {
		at := setting.SetAt.UTC().Format(time.RFC3339)
		out.Setting.SetAt = &at
	}
	for _, threshold := range apiv3.AllAutoAnswerThresholds() {
		floor, on := domain.AutoAnswerMinConfidence(threshold)
		if !on {
			continue
		}
		figures, err := s.stores.AutoAnswerSettings.CountAutoAnswerFigures(ctx, actor.UserID, floor)
		if err != nil {
			return out, err
		}
		figures.Threshold = threshold
		out.Figures = append(out.Figures, figures)
	}
	return out, nil
}

// SetAutoAnswerThreshold changes the global threshold of the signed-in person.
func (s *Service) SetAutoAnswerThreshold(ctx context.Context, actor domain.Actor, threshold apiv3.AutoAnswerThreshold) error {
	if err := requireHumanActor(actor); err != nil {
		return err
	}
	if !threshold.Valid() {
		return domain.InvalidInput(apiv3.CodeInvalidField, "Unknown threshold.", "Use never, from_95, from_90 or from_80.")
	}
	return s.stores.AutoAnswerSettings.SetAutoAnswerThreshold(ctx, actor.UserID, threshold, s.clock.Now().UTC())
}

// autoAnswerCard loads a card addressed to the signed-in person.
func (s *Service) autoAnswerCard(ctx context.Context, actor domain.Actor, requestID int64) (uiports.UIQuestionActionRow, int64, error) {
	if err := requireHumanActor(actor); err != nil {
		return uiports.UIQuestionActionRow{}, 0, err
	}
	q, err := s.stores.Questions.GetUIQuestionForAction(ctx, actor.UserID, requestID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && q.Kind != "request") {
		return q, 0, domain.NotFound(apiv3.CodeNotFound, "Question was not found.", "Verify request_id.")
	}
	if err != nil {
		return q, 0, fmt.Errorf("load question %d: %w", requestID, err)
	}
	humanAgentID, _, err := s.resolveHumanRecipient(ctx, actor.UserID, requestID)
	return q, humanAgentID, err
}

func alreadyResolved() error {
	return domain.Conflict(apiv3.CodeAlreadyResolved, "This question has already been answered or closed.", "Refresh For You.")
}

// HoldUIQuestion takes a card: no automatic answer leaves for it.
func (s *Service) HoldUIQuestion(ctx context.Context, actor domain.Actor, requestID int64) (apiv3.AutoAnswerHoldResponse, error) {
	out := apiv3.AutoAnswerHoldResponse{RequestID: requestID}
	if _, _, err := s.autoAnswerCard(ctx, actor, requestID); err != nil {
		return out, err
	}
	facts, err := s.stores.AutoAnswers.LoadAutoAnswerFacts(ctx, []int64{requestID})
	if err != nil {
		return out, err
	}
	status, ok, err := s.stores.AutoAnswers.HoldAutoAnswerTx(ctx, requestID, facts[requestID].CreatedAt.Add(domain.AutoAnswerDelay))
	if err != nil {
		return out, err
	}
	if !ok || status != apiv3.AutoAnswerStatusHeld {
		return out, alreadyResolved()
	}
	out.Status = status
	return out, nil
}

// autoAnswerRecord loads the automatic answer of a card.
func (s *Service) autoAnswerRecord(ctx context.Context, requestID int64) (domain.AutoAnswerRecord, error) {
	rec, err := s.stores.AutoAnswers.GetAutoAnswerRecord(ctx, requestID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && rec.Status == apiv3.AutoAnswerStatusHeld) {
		return rec, domain.NotFound(apiv3.CodeNotFound, "This question was not answered automatically.", "Refresh For You.")
	}
	return rec, err
}

// AutoAnswerCorrectionFacts returns what is known before correcting.
func (s *Service) AutoAnswerCorrectionFacts(ctx context.Context, actor domain.Actor, requestID int64) (apiv3.AutoAnswerCorrectionFacts, error) {
	if _, _, err := s.autoAnswerCard(ctx, actor, requestID); err != nil {
		return apiv3.AutoAnswerCorrectionFacts{}, err
	}
	rec, err := s.autoAnswerRecord(ctx, requestID)
	if err != nil {
		return apiv3.AutoAnswerCorrectionFacts{}, err
	}
	out, err := s.stores.AutoAnswers.LoadAutoAnswerCorrectionFacts(ctx, requestID, rec)
	if err != nil {
		return out, err
	}
	// The person's own settings, not the card's open facts: a card already
	// answered has no open wait, and its correction still needs them.
	settings, err := s.stores.AutoAnswers.LoadAutoAnswerSettings(ctx, requestID, actor.UserID)
	if err != nil {
		return out, err
	}
	setting, scope := settings.Governing()
	out.Threshold, out.ThresholdScope, out.ProjectID = setting.Threshold, scope, settings.ProjectID
	return out, nil
}

// CorrectAutoAnswer writes the person's right answer, once per card. The first
// answer stays written.
func (s *Service) CorrectAutoAnswer(ctx context.Context, actor domain.Actor, requestID int64, in apiv3.AutoAnswerCorrectionRequest) (CorrectAutoAnswerResult, error) {
	out := CorrectAutoAnswerResult{RequestID: requestID}
	q, humanAgentID, err := s.autoAnswerCard(ctx, actor, requestID)
	if err != nil {
		return out, err
	}
	rec, err := s.autoAnswerRecord(ctx, requestID)
	if err != nil {
		return out, err
	}
	if !domain.CanTransitionAutoAnswer(rec.Status, apiv3.AutoAnswerStatusCorrected) {
		return out, domain.Conflict(apiv3.CodeAlreadyResolved, "This answer has already been corrected.", "Write a message in the thread.")
	}
	if err := checkQuestionThreadWritable(q.ThreadState, "This thread is closed: no more replies allowed.", "Reopen the thread, then correct the answer."); err != nil {
		return out, err
	}
	text := strings.TrimSpace(in.Body)
	if text == "" && (len(in.Options) == 0 || slices.Equal(in.Options, []int{rec.Option})) {
		return out, domain.InvalidInput(apiv3.CodeInvalidField, "A correction must change the option or carry a text.", "Select another option or write the right answer.")
	}
	right, err := buildUIAnswerContent(q.RawOptions, in.Options, text)
	if err != nil {
		return out, err
	}
	sent, err := buildUIAnswerContent(q.RawOptions, []int{rec.Option}, "")
	if err != nil {
		return out, err
	}
	_, data, err := domain.EncodeEventFields(domain.AnswerCorrectedEvent{RequestID: requestID})
	if err != nil {
		return out, err
	}
	messageID, ok, err := s.stores.AutoAnswers.CorrectAutoAnswerTx(ctx, uiports.CorrectAutoAnswerParams{
		RequestID:         requestID,
		ThreadID:          q.ThreadID,
		ThreadOwnerUserID: q.ThreadOwnerUserID,
		ThreadTeamID:      q.ThreadTeamID,
		HumanAgentID:      humanAgentID,
		MessageContent:    domain.AutoAnswerCorrectionText(requestID, sent, right),
		ResultSummary:     domain.TruncateRunes(domain.AutoAnswerCorrectionResult(sent, right), 300),
		EventDataJSON:     data,
		Now:               s.clock.Now().UTC(),
	})
	if err != nil {
		return out, err
	}
	if !ok {
		return out, domain.Conflict(apiv3.CodeAlreadyResolved, "This answer has already been corrected.", "Write a message in the thread.")
	}
	out.ThreadID, out.MessageID = q.ThreadID, messageID
	return out, nil
}

// AutoAnswerDepartures returns when the automatic answer of each card leaves; a
// card that stays with the person is absent.
func (s *Service) AutoAnswerDepartures(ctx context.Context, requestIDs []int64, notBefore time.Time) (map[int64]time.Time, error) {
	out := map[int64]time.Time{}
	if s.stores.AutoAnswers == nil || len(requestIDs) == 0 {
		return out, nil
	}
	facts, err := s.stores.AutoAnswers.LoadAutoAnswerFacts(ctx, requestIDs)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	for id, f := range facts {
		if at, ok := domain.PlanAutoAnswerSend(f, notBefore, now); ok {
			out[id] = at
		}
	}
	return out, nil
}
