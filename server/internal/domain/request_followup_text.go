package domain

import "fmt"

func RequestFollowupText(req RequestFollowupRequest, reason RequestFollowupReason) string {
	request := requestFollowupName(req)
	switch reason {
	case RequestFollowupReasonRequesterOrphaned:
		return fmt.Sprintf("Odea: nobody holds your %s any more: the session that held it has ended with no successor. "+
			"To send it again, use `odea request %d --to <session>`.", request, req.ThreadID)
	case RequestFollowupReasonSuccessorTakeover:
		return fmt.Sprintf("Odea reminder: the session that held %s has ended and handed it over to you, and no answer has been posted yet. ", request) +
			requestFollowupSettleLine(req)
	}
	return fmt.Sprintf("Odea reminder: %s is still open and nobody has answered it. ", request) + requestFollowupSettleLine(req)
}

func requestFollowupName(req RequestFollowupRequest) string {
	name := fmt.Sprintf("request %d in thread %d", req.MessageID, req.ThreadID)
	if req.Excerpt != "" {
		name += fmt.Sprintf(" (\"%s\")", req.Excerpt)
	}
	return name
}

func requestFollowupSettleLine(req RequestFollowupRequest) string {
	return fmt.Sprintf("Settle it with `odea status %d in_progress` while you work on it, or `odea status %d done --result \"<line>\"` "+
		"when it is finished. To answer it, use `odea write %d --reply-to %d`.",
		req.MessageID, req.MessageID, req.ThreadID, req.MessageID)
}
