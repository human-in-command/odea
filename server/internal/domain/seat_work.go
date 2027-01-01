package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

type SeatWork struct {
	Requests []SeatWorkRequest
	Threads  []SeatWorkThread
}

func (work SeatWork) IsEmpty() bool { return len(work.Requests) == 0 && len(work.Threads) == 0 }

func (work SeatWork) RequestIDs() []int64 {
	requests := make([]int64, 0, len(work.Requests))
	for _, request := range work.Requests {
		requests = append(requests, request.MessageID)
	}
	return requests
}

func (work SeatWork) requestsText() string {
	named := make([]string, 0, len(work.Requests))
	for _, request := range work.Requests {
		named = append(named, fmt.Sprintf("#%d in thread #%d %q", request.MessageID, request.ThreadID, request.Subject))
	}
	return welcomeCounted(len(named), "open request") + " (" + strings.Join(named, ", ") + ")"
}

func (work SeatWork) threadsText() string {
	named := make([]string, 0, len(work.Threads))
	for _, thread := range work.Threads {
		named = append(named, fmt.Sprintf("#%d %q", thread.ThreadID, thread.Subject))
	}
	return welcomeCounted(len(named), "open thread") + " (" + strings.Join(named, ", ") + ")"
}

func (work SeatWork) text() string {
	var parts []string
	if len(work.Requests) > 0 {
		parts = append(parts, work.requestsText())
	}
	if len(work.Threads) > 0 {
		parts = append(parts, work.threadsText())
	}
	return strings.Join(parts, " and ")
}

func (work SeatWork) CheckNothingLeft(crewID int64, seat SeatKey, seatName string, isOwn, isConfirmed bool) *Refusal {
	if isConfirmed || work.IsEmpty() {
		return nil
	}
	command := fmt.Sprintf("odea crew ready %d", crewID)
	if !isOwn {
		command += " --seat " + string(seat)
	}
	threads := make([]int64, 0, len(work.Threads))
	for _, thread := range work.Threads {
		threads = append(threads, thread.ThreadID)
	}
	return Conflict(apiv3.CodeConfirmationRequired, fmt.Sprintf("The seat %q still has %s.", seatName, work.text()),
		fmt.Sprintf("Finish first, or leave it as it is: %s --confirm.", command)).
		WithDetail("open_requests", work.RequestIDs()).WithDetail("open_threads", threads)
}

func (work SeatWork) LineToReceiver(seat, crew string) string {
	line := fmt.Sprintf("The seat %q left the crew %q.", seat, crew)
	if len(work.Requests) > 0 {
		line += " Answer in its place: " + work.requestsText() + "."
	}
	if len(work.Threads) > 0 {
		line += " It leaves " + work.threadsText() + ", which you may finish or close."
	}
	return line
}
