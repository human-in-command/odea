package domain

import (
	"fmt"
	"strings"
)

const seatRequestsListed = 5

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
	if len(elsewhere) == 1 {
		waiting := elsewhere[0]
		return []ConductReminder{{Rule: ConductRuleOpenRequests, Line: fmt.Sprintf(
			"request #%d in thread %d still waits for you: answer it with `odea write %d --reply-to %d`, or close it with `odea status %d done --result \"...\"`. Without an answer, it goes to the seat above.",
			waiting.MessageID, waiting.ThreadID, waiting.ThreadID, waiting.MessageID, waiting.MessageID)}}
	}
	listed := make([]string, 0, seatRequestsListed)
	for _, waiting := range elsewhere[:min(len(elsewhere), seatRequestsListed)] {
		listed = append(listed, fmt.Sprintf("#%d in thread %d", waiting.MessageID, waiting.ThreadID))
	}
	list := strings.Join(listed, ", ")
	if more := len(elsewhere) - len(listed); more > 0 {
		list += fmt.Sprintf(" (+%d more)", more)
	}
	return []ConductReminder{{Rule: ConductRuleOpenRequests, Line: fmt.Sprintf(
		"%d requests in other threads still wait for you (%s): answer with `odea write <thread> --reply-to <id>`, or close with `odea status <id> done --result \"...\"`. Without an answer, they go to the seat above.",
		len(elsewhere), list)}}
}
