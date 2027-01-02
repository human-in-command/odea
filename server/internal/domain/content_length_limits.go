package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"odea/shared/apiv3"
)

// Plain-text length limits enforced in the domain for columns with relaxed SQL CHECK bounds (#1840).
const (
	PresetTitleMaxLen                   = 100
	ThreadPinNoteMaxLen                 = 120
	JoinRequestReasonMaxLen             = 200
	EntryRequestDecisionNoteMax         = 300
	OperatorEntryRequestDecisionNoteMax = 4000
	MandateLineMaxLen                   = 200
	DecisionTextMaxLen                  = 500
	ServedWelcomeBodyMaxLen             = 64000
	PermissionReasonMaxLen              = 300
	ProposalDecisionReasonMaxLen        = 500
)

func ValidatePresetTitle(raw string) (string, *Refusal) {
	title := strings.TrimSpace(raw)
	trimmed := utf8.RuneCountInString(title)
	if trimmed == 0 || trimmed > PresetTitleMaxLen || strings.ContainsAny(title, "\r\n") {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"Preset title must be a single line between 1 and 100 characters.",
			"Provide a valid preset title.",
			apiv3.FieldProblem{Name: "title", Problem: "must be 1..100 single-line characters"},
		)
	}
	return title, nil
}

func ValidatePresetContent(raw string) (string, *Refusal) {
	content := strings.TrimSpace(raw)
	if content == "" {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"Preset content cannot be empty.",
			"Provide non-empty preset content.",
			apiv3.FieldProblem{Name: "content", Problem: "required"},
		)
	}
	return content, nil
}

func ValidateThreadPinNote(kind string, rawNote *string) (*string, *Refusal) {
	if rawNote == nil {
		return nil, nil
	}
	trimmed := strings.Join(strings.Fields(*rawNote), " ")
	if trimmed == "" {
		return nil, nil
	}
	if kind != "waiting" {
		return nil, InvalidInput(
			apiv3.CodeInvalidField,
			"note is only allowed when kind is 'waiting'.",
			"Omit note for pin/background marks.",
		)
	}
	if utf8.RuneCountInString(trimmed) > ThreadPinNoteMaxLen {
		return nil, InvalidInput(
			apiv3.CodeInvalidField,
			"note exceeds 120 characters.",
			"Shorten the note.",
		)
	}
	return &trimmed, nil
}

func ValidateJoinRequestReason(raw string) (string, *Refusal) {
	reason := strings.TrimSpace(raw)
	trimmed := utf8.RuneCountInString(reason)
	if trimmed == 0 || trimmed > JoinRequestReasonMaxLen {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"A join request reason between 1 and 200 characters is required.",
			"Provide a concise one-line 'reason' explaining why you want to join.",
			apiv3.FieldProblem{Name: "reason", Problem: "must be 1..200 characters"},
		)
	}
	return reason, nil
}

func NormalizeEntryRequestDecisionNote(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	capped := TruncateRunes(trimmed, EntryRequestDecisionNoteMax)
	return &capped
}

func PrepareEntryRequestRejectionReason(actor Actor, raw string) (string, *string, *Refusal) {
	trimmed := strings.TrimSpace(raw)
	if actor.Kind != ActorOperator {
		return trimmed, NormalizeEntryRequestDecisionNote(trimmed), nil
	}
	if utf8.RuneCountInString(trimmed) > OperatorEntryRequestDecisionNoteMax {
		return "", nil, InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Rejection reason cannot exceed %d characters.", OperatorEntryRequestDecisionNoteMax),
			fmt.Sprintf("Shorten the reason to %d characters or fewer.", OperatorEntryRequestDecisionNoteMax),
			apiv3.FieldProblem{Name: "reason", Problem: fmt.Sprintf("must be at most %d characters", OperatorEntryRequestDecisionNoteMax)},
		)
	}
	if trimmed == "" {
		return "", nil, nil
	}
	return trimmed, &trimmed, nil
}

func ValidateMandateLine(raw string) (string, *Refusal) {
	line := strings.TrimSpace(raw)
	if line == "" {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"A summary line is required to take the mandate.",
			"Provide a non-empty 'line' describing the human'trimmed latest instruction.",
			apiv3.FieldProblem{Name: "line", Problem: "required"},
		)
	}
	if strings.ContainsAny(line, "\r\n") {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"The mandate summary line must be a single line.",
			"Remove line breaks from 'line'.",
			apiv3.FieldProblem{Name: "line", Problem: "single_line"},
		)
	}
	if utf8.RuneCountInString(line) > MandateLineMaxLen {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"The mandate summary line exceeds 200 characters.",
			"Shorten 'line' to 200 characters or fewer.",
			apiv3.FieldProblem{Name: "line", Problem: "too_long"},
		)
	}
	return line, nil
}

func ValidateDecisionText(raw string) (string, *Refusal) {
	text := strings.TrimSpace(raw)
	trimmed := utf8.RuneCountInString(text)
	if trimmed == 0 || trimmed > DecisionTextMaxLen {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Decision text must be between 1 and %d characters.", DecisionTextMaxLen),
			"Provide a concise decision text.",
			apiv3.FieldProblem{Name: "text", Problem: fmt.Sprintf("must be 1..%d characters", DecisionTextMaxLen)},
		)
	}
	return text, nil
}

func ValidateBlockCaption(raw string) (*string, *Refusal) {
	capStr := strings.TrimSpace(raw)
	if capStr == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(capStr) > BlockCaptionMaxLen {
		return nil, InvalidInput(
			apiv3.CodeInvalidField,
			"Caption exceeds 500 characters.",
			"Shorten the caption.",
		)
	}
	return &capStr, nil
}

func ValidateProposalReason(raw *string) (*string, *Refusal) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > ProposalReasonMax {
		return nil, InvalidInput(
			apiv3.CodeInvalidField,
			"Reason exceeds 500 characters.",
			"Shorten the reason.",
		)
	}
	return &trimmed, nil
}

func ValidateProposalDecisionReason(raw *string) (*string, *Refusal) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > ProposalDecisionReasonMaxLen {
		return nil, InvalidInput(
			apiv3.CodeInvalidField,
			"Rejection reason cannot exceed 500 characters.",
			"Shorten the reason.",
		)
	}
	return &trimmed, nil
}

func ValidateSecretNote(raw string) (*string, *Refusal) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > SecretNoteMaxLen {
		return nil, InvalidInput(
			apiv3.CodeInvalidField,
			"Secret note exceeds 200 characters.",
			"Shorten the note to at most 200 characters.",
			apiv3.FieldProblem{Name: "note", Problem: "must be at most 200 characters"},
		)
	}
	return &trimmed, nil
}

func NormalizeServedWelcomeBody(raw string) string {
	return TruncateRunes(raw, ServedWelcomeBodyMaxLen)
}

func NormalizePermissionReason(raw string) string {
	return TruncateRunes(strings.TrimSpace(raw), PermissionReasonMaxLen)
}
