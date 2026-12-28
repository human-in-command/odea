package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"odea/shared/apiv3"
)

type ThreadStateEntry string

const (
	ThreadStateFromAPI       ThreadStateEntry = "api"
	ThreadStateFromInterface ThreadStateEntry = "interface"
)

const threadDecisionTextMax = 500

func ValidateThreadClose(entry ThreadStateEntry, thread Thread, conclusion string, confirm bool, pendingRequests int) (string, *Refusal) {
	if ref := refuseThreadClose(entry, thread.State); ref != nil {
		return "", ref
	}
	clean := strings.TrimSpace(conclusion)
	if entry == ThreadStateFromAPI {
		if clean == "" {
			return "", InvalidInput(
				apiv3.CodeInvalidField,
				"A conclusion is required to close a thread.",
				"Provide a concise conclusion summarizing the outcome.",
				apiv3.FieldProblem{Name: "conclusion", Problem: "is required"},
			)
		}
		if utf8.RuneCountInString(clean) > apiv3.LineMaxLen {
			return "", InvalidInput(
				apiv3.CodeLineTooLong,
				fmt.Sprintf("Conclusion must be at most %d characters.", apiv3.LineMaxLen),
				fmt.Sprintf("Shorten the conclusion to %d characters or fewer.", apiv3.LineMaxLen),
				apiv3.FieldProblem{Name: "conclusion", Problem: fmt.Sprintf("must be at most %d characters", apiv3.LineMaxLen)},
			)
		}
	}
	if pendingRequests > 0 && !confirm {
		return "", PreFlightRequired(
			apiv3.CodePendingRequests,
			fmt.Sprintf("This thread still has %d open request(s).", pendingRequests),
			"Resolve the open requests first or retry with confirm=true.",
		)
	}
	return clean, nil
}

func refuseThreadClose(entry ThreadStateEntry, state string) *Refusal {
	if entry == ThreadStateFromInterface {
		if state != ThreadStateOpen {
			return Conflict(apiv3.CodeThreadClosed, "Thread is already closed or archived.", "Nothing to close.")
		}
		return nil
	}
	switch state {
	case ThreadStateArchived:
		return Conflict(apiv3.CodeThreadArchived, "This thread is archived and cannot be closed.", "Archived threads are read-only.")
	case ThreadStateClosed:
		return Conflict(apiv3.CodeAlreadyClosed, "This thread is already closed.", "No action is needed; reopen the thread if work must continue.")
	}
	return nil
}

func ValidateThreadReopen(entry ThreadStateEntry, thread Thread, reason string) (string, *Refusal) {
	if ref := refuseThreadReopen(entry, thread.State); ref != nil {
		return "", ref
	}
	clean := strings.TrimSpace(reason)
	if entry == ThreadStateFromAPI && utf8.RuneCountInString(clean) > apiv3.LineMaxLen {
		return "", InvalidInput(
			apiv3.CodeLineTooLong,
			fmt.Sprintf("Reopen reason must be at most %d characters.", apiv3.LineMaxLen),
			fmt.Sprintf("Shorten the reason to %d characters or fewer.", apiv3.LineMaxLen),
			apiv3.FieldProblem{Name: "reason", Problem: fmt.Sprintf("must be at most %d characters", apiv3.LineMaxLen)},
		)
	}
	return clean, nil
}

func refuseThreadReopen(entry ThreadStateEntry, state string) *Refusal {
	human := entry == ThreadStateFromInterface
	switch state {
	case ThreadStateArchived:
		if human {
			return Conflict(apiv3.CodeThreadArchived, "Archived threads cannot be reopened.", "Open a new thread instead.")
		}
		return Conflict(apiv3.CodeThreadArchived, "This thread is archived and cannot be reopened.", "Open a new thread referring to this one instead.")
	case ThreadStateOpen:
		if human {
			return Conflict(apiv3.CodeAlreadyOpen, "Thread is already open.", "Nothing to reopen.")
		}
		return Conflict(apiv3.CodeAlreadyOpen, "This thread is already open.", "You can post messages directly in this thread.")
	}
	return nil
}

func ThreadCloseLines(entry ThreadStateEntry, conclusion string) (content, decision string) {
	if entry != ThreadStateFromInterface {
		return "Thread closed: " + conclusion, TruncateRunes(conclusion, threadDecisionTextMax)
	}
	if conclusion == "" {
		return "Thread closed by operator.", "Thread closed by operator"
	}
	return "Thread closed by operator: " + conclusion, TruncateRunes(conclusion, threadDecisionTextMax)
}

func ThreadReopenLines(entry ThreadStateEntry, reason string) (content, decision string) {
	content = "Thread reopened"
	if entry == ThreadStateFromInterface {
		content += " by operator"
	}
	if reason == "" {
		return content + ".", "Thread reopened"
	}
	return content + ": " + reason, TruncateRunes(reason, threadDecisionTextMax)
}

func ValidateThreadRename(raw string) (string, *Refusal) {
	subject := strings.TrimSpace(raw)
	if length := utf8.RuneCountInString(subject); length < 3 || length > 200 || strings.ContainsAny(subject, "\r\n") {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"Thread subject must be a single line between 3 and 200 characters.",
			"Provide a valid subject.",
			apiv3.FieldProblem{Name: "subject", Problem: "must be 3..200 single-line characters"},
		)
	}
	return subject, nil
}

func ValidateThreadAccessChange(state, scope, access string) *Refusal {
	if ref := RefuseArchivedThreadAccess(state); ref != nil {
		return ref
	}
	if scope == ThreadScopeTeam && access == ThreadAccessFree {
		return Conflict(
			apiv3.CodeTeamAccess,
			"A team thread is never open-access: entry is only via an availability or an invitation.",
			"Leave the thread on 'invitation'.",
		)
	}
	return nil
}

func RefuseArchivedThreadAccess(state string) *Refusal {
	if state != ThreadStateArchived {
		return nil
	}
	return Conflict(apiv3.CodeThreadArchived, "Archived threads cannot change access.", "Choose an active thread.")
}

func EntryRequestRejectedLine(threadID int64, reason string) string {
	line := fmt.Sprintf("Join request for thread #%d was rejected", threadID)
	if reason != "" {
		line += ": " + reason
	}
	return TruncateRunes(line, 200)
}
