package domain

import "fmt"

func SeatRequestsReminder(requests []SeatWorkRequest, writtenIn int64) []ConductReminder {
	var elsewhere []SeatWorkRequest
	for _, request := range requests {
		if request.ThreadID != writtenIn {
			elsewhere = append(elsewhere, request)
		}
	}
	if len(elsewhere) == 0 {
		return nil
	}
	oldest, others, goesUp := elsewhere[0], "", "it goes up"
	if more := len(elsewhere) - 1; more > 0 {
		others, goesUp = fmt.Sprintf(", and %d more in other threads", more), "they go up"
	}
	return []ConductReminder{{Rule: ConductRuleOpenRequests, Line: fmt.Sprintf(
		"request #%d in thread %d still waits for you%s: answer it with `odea write %d --reply-to %d`, or close it with `odea status %d done --result \"...\"`. Without an answer, %s.",
		oldest.MessageID, oldest.ThreadID, others, oldest.ThreadID, oldest.MessageID, oldest.MessageID, goesUp)}}
}
