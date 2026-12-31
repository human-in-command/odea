package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

type QuestionUrgency = apiv3.QuestionUrgency

const (
	QuestionExpiresInMin       = 2 * time.Minute
	QuestionExpiresInMax       = 60 * time.Minute
	QuestionTimedPerSession    = 1
	QuestionTimedPerThread     = 2
	QuestionBlockingPerSession = 1
	QuestionTimedBudget        = 3
	QuestionTimedBudgetWindow  = 60 * time.Minute
)

func ParseQuestionUrgency(raw string) (apiv3.QuestionUrgency, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return apiv3.QuestionUrgencyNormal, nil
	}
	urgency := apiv3.QuestionUrgency(trimmed)
	if !urgency.Valid() {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("request.urgency %q is not a known urgency.", raw),
			"Use blocking, normal or background, or omit 'urgency'.",
			apiv3.FieldProblem{Name: "request.urgency", Problem: "unknown urgency"},
		)
	}
	return urgency, nil
}

func ParseQuestionExpiresIn(raw string) (time.Duration, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	duration, err := time.ParseDuration(trimmed)
	if err != nil || duration%time.Minute != 0 || duration < QuestionExpiresInMin || duration > QuestionExpiresInMax {
		return 0, InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("request.expires_in %q is not a whole number of minutes between 2m and 60m.", raw),
			"Give a whole number of minutes from 2m to 60m, such as 5m or 30m, or omit 'expires_in'.",
			apiv3.FieldProblem{Name: "request.expires_in", Problem: "outside 2m to 60m"},
		)
	}
	return duration, nil
}

func ValidateQuestionTiming(urgencyRaw, expiresInRaw string, question, toHuman bool) (QuestionTiming, error) {
	urgency, err := ParseQuestionUrgency(urgencyRaw)
	if err != nil {
		return QuestionTiming{}, err
	}
	expiresIn, err := ParseQuestionExpiresIn(expiresInRaw)
	if err != nil {
		return QuestionTiming{}, err
	}
	explicit := strings.TrimSpace(urgencyRaw) != "" || expiresIn > 0
	if explicit && !question {
		return QuestionTiming{}, InvalidInput(
			apiv3.CodeInvalidField,
			"request.urgency and request.expires_in only apply to a human question.",
			"Mark the request as a question (request.question: true), or omit 'urgency' and 'expires_in'.",
			apiv3.FieldProblem{Name: "request.urgency", Problem: "requires a question"},
		)
	}
	if explicit && !toHuman {
		return QuestionTiming{}, InvalidInput(
			apiv3.CodeInvalidField,
			"request.urgency and request.expires_in need a human addressed by the question.",
			"Address the question to a person, or omit 'urgency' and 'expires_in'.",
			apiv3.FieldProblem{Name: "request.urgency", Problem: "no human addressed"},
		)
	}
	if expiresIn > 0 && urgency == apiv3.QuestionUrgencyBackground {
		return QuestionTiming{}, InvalidInput(
			apiv3.CodeInvalidField,
			"A background question cannot expire: background work waits for its answer.",
			"Remove 'expires_in', or use urgency blocking or normal with it.",
			apiv3.FieldProblem{Name: "request.expires_in", Problem: "incompatible with background urgency"},
		)
	}
	return QuestionTiming{Urgency: urgency, ExpiresIn: expiresIn, Timed: expiresIn > 0}, nil
}

func EvaluateQuestionUrgency(timing QuestionTiming, counts QuestionOpenCounts) error {
	if timing.Timed && counts.ExpiredInWindow >= QuestionTimedBudget {
		return Conflict(
			apiv3.CodeTimedBudgetExceeded,
			fmt.Sprintf("%d timed questions of this session expired without an answer in the last hour: the human is not answering timed questions.", counts.ExpiredInWindow),
			"Post this question without --expires-in: it waits for its answer.",
		).WithDetail("expired_in_window", counts.ExpiredInWindow)
	}
	if timing.Timed && counts.TimedInSession >= QuestionTimedPerSession {
		return Conflict(
			apiv3.CodeTimedQuestionOpen,
			fmt.Sprintf("Timed question #%d of this session is still open.", counts.FirstTimedInSession),
			fmt.Sprintf("Wait for question #%d to be answered or to expire (odea show-request %d), or post this one without --expires-in.", counts.FirstTimedInSession, counts.FirstTimedInSession),
		).WithDetail("request_id", counts.FirstTimedInSession)
	}
	if timing.Timed && counts.TimedInThread >= QuestionTimedPerThread {
		return Conflict(
			apiv3.CodeTimedQuestionOpen,
			fmt.Sprintf("%d timed questions are already open in this thread (first: #%d).", counts.TimedInThread, counts.FirstTimedInThread),
			fmt.Sprintf("Wait for question #%d to be answered or to expire (odea show-request %d), or post this one without --expires-in.", counts.FirstTimedInThread, counts.FirstTimedInThread),
		).WithDetail("request_id", counts.FirstTimedInThread)
	}
	if timing.Urgency == apiv3.QuestionUrgencyBlocking && counts.BlockingInSession >= QuestionBlockingPerSession {
		return Conflict(
			apiv3.CodeBlockingQuestionOpen,
			fmt.Sprintf("Blocking question #%d of this session is still open.", counts.FirstBlockingInSession),
			fmt.Sprintf("Wait for question #%d to be answered (odea show-request %d), or post this one with --urgency normal.", counts.FirstBlockingInSession, counts.FirstBlockingInSession),
		).WithDetail("request_id", counts.FirstBlockingInSession)
	}
	return nil
}
