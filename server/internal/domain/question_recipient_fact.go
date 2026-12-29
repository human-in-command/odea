package domain

import (
	"strings"
	"time"

	"odea/shared/apiv3"
)

type QuestionRecipientFact struct {
	AgentID       int64
	UserID        *int64
	AgentName     string
	DisplayName   string
	AgentType     string
	DoneAt        *time.Time
	Result        string
	AnswerOptions []int
	AnswerText    string
	AnsweredAt    *time.Time
	LeftAt        *time.Time
}

func BuildQuestionAnswerState(
	mode apiv3.QuestionAnswerMode,
	messageAnsweredAt *time.Time,
	messageAnsweredBy *int64,
	messageAnswerOpts []int,
	messageAnswerText string,
	automatic bool,
	isOperator bool,
	recipients []QuestionRecipientFact,
) *apiv3.QuestionAnswerState {
	effMode := mode.Effective()
	answers := make([]apiv3.QuestionRecipientAnswer, 0)
	missing := make([]apiv3.QuestionMissingPerson, 0)
	left := make([]apiv3.QuestionMissingPerson, 0)
	closed := make([]apiv3.QuestionMissingPerson, 0)
	humanCount := 0
	var fallbackBy *QuestionRecipientFact

	for idx := range recipients {
		rec := recipients[idx]
		if !IsHumanAgentType(rec.AgentType) {
			continue
		}
		humanCount++
		if messageAnsweredBy != nil && rec.AgentID == *messageAnsweredBy {
			copied := rec
			fallbackBy = &copied
		}
		handle := FormatHumanHandle(rec.AgentName)
		name := strings.TrimSpace(rec.DisplayName)
		if name == "" {
			name = rec.AgentName
		}
		switch {
		case rec.AnsweredAt != nil:
			entry := apiv3.QuestionRecipientAnswer{
				AgentID:    rec.AgentID,
				UserID:     rec.UserID,
				Handle:     handle,
				Name:       name,
				AnsweredAt: rec.AnsweredAt.UTC().Format(time.RFC3339Nano),
				Options:    rec.AnswerOptions,
				Text:       rec.AnswerText,
				Result:     rec.Result,
			}
			if automatic && effMode == apiv3.QuestionAnswerModeAny {
				markAutomaticEntry(&entry, isOperator)
			}
			answers = append(answers, entry)
		case rec.LeftAt != nil:
			person := missingPersonOf(rec)
			leftAt := rec.LeftAt.UTC().Format(time.RFC3339Nano)
			person.LeftAt = &leftAt
			left = append(left, person)
		case effMode == apiv3.QuestionAnswerModeEach && rec.DoneAt != nil:
			closed = append(closed, missingPersonOf(rec))
		default:
			if effMode == apiv3.QuestionAnswerModeAny && messageAnsweredAt != nil {
				continue
			}
			missing = append(missing, missingPersonOf(rec))
		}
	}

	if humanCount == 0 && messageAnsweredAt == nil {
		return nil
	}

	if effMode == apiv3.QuestionAnswerModeAny && messageAnsweredAt != nil && len(answers) == 0 && fallbackBy != nil {
		answers = append(answers, buildLegacyRecipientAnswer(*fallbackBy, *messageAnsweredAt, messageAnswerOpts, messageAnswerText, automatic, isOperator))
	}

	expectedCount, settled := questionAnswerCounts(effMode, messageAnsweredAt, len(answers), len(missing), len(left))

	return &apiv3.QuestionAnswerState{
		Mode:          effMode,
		Settled:       settled,
		AnsweredCount: len(answers),
		ExpectedCount: expectedCount,
		Answers:       answers,
		Missing:       missing,
		Left:          left,
		Closed:        closed,
	}
}

func missingPersonOf(rec QuestionRecipientFact) apiv3.QuestionMissingPerson {
	name := strings.TrimSpace(rec.DisplayName)
	if name == "" {
		name = rec.AgentName
	}
	return apiv3.QuestionMissingPerson{AgentID: rec.AgentID, UserID: rec.UserID, Handle: FormatHumanHandle(rec.AgentName), Name: name}
}

func buildLegacyRecipientAnswer(
	fallback QuestionRecipientFact,
	answeredAt time.Time,
	answerOpts []int,
	answerText string,
	automatic bool,
	isOperator bool,
) apiv3.QuestionRecipientAnswer {
	name := strings.TrimSpace(fallback.DisplayName)
	if name == "" {
		name = fallback.AgentName
	}
	entry := apiv3.QuestionRecipientAnswer{
		AgentID:    fallback.AgentID,
		UserID:     fallback.UserID,
		Handle:     FormatHumanHandle(fallback.AgentName),
		Name:       name,
		AnsweredAt: answeredAt.UTC().Format(time.RFC3339Nano),
		Options:    answerOpts,
		Text:       answerText,
		Result:     fallback.Result,
	}
	if automatic {
		markAutomaticEntry(&entry, isOperator)
	}
	return entry
}

func markAutomaticEntry(entry *apiv3.QuestionRecipientAnswer, isOperator bool) {
	if isOperator {
		autoFlag := true
		entry.Automatic = &autoFlag
		return
	}
	if entry.Text != "" {
		entry.Text = AutomaticAnswerText(entry.Text)
	}
}

func questionAnswerCounts(mode apiv3.QuestionAnswerMode, messageAnsweredAt *time.Time, answeredCount, missingCount, leftCount int) (int, bool) {
	if mode == apiv3.QuestionAnswerModeEach {
		return answeredCount + missingCount, missingCount == 0 || messageAnsweredAt != nil
	}
	expectedCount := 0
	if answeredCount > 0 || missingCount > 0 {
		expectedCount = 1
	}
	settled := messageAnsweredAt != nil || answeredCount > 0 || (missingCount == 0 && leftCount > 0)
	return expectedCount, settled
}

func BuildDeliveryAnswerProgress(state *apiv3.QuestionAnswerState) *apiv3.DeliveryAnswerProgress {
	if state == nil || state.Mode != apiv3.QuestionAnswerModeEach {
		return nil
	}
	missing := make([]string, 0, len(state.Missing))
	for _, person := range state.Missing {
		if person.Handle != "" {
			missing = append(missing, person.Handle)
		} else if person.Name != "" {
			missing = append(missing, person.Name)
		}
	}
	return &apiv3.DeliveryAnswerProgress{
		AnsweredCount: state.AnsweredCount,
		ExpectedCount: state.ExpectedCount,
		Missing:       missing,
	}
}
