package domain

import (
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

type SeatWork struct {
	Requests []SeatWorkRequest
	Threads  []SeatWorkThread
	Others   int
}

func (work SeatWork) IsEmpty() bool {
	return len(work.Requests) == 0 && len(work.Threads) == 0 && work.Others == 0
}

func (work SeatWork) PassedOnly(passed []int64) SeatWork {
	kept := slices.DeleteFunc(slices.Clone(work.Requests), func(request SeatWorkRequest) bool { return !slices.Contains(passed, request.MessageID) })
	return SeatWork{Requests: kept, Threads: work.Threads, Others: work.Others}
}

func (work SeatWork) RequestsBeforeLink() []int64 {
	var requests []int64
	for _, request := range work.Requests {
		if request.IsBeforeLink {
			requests = append(requests, request.MessageID)
		}
	}
	return requests
}

func (work SeatWork) ShareAmong(receivers []SeatPlaceLoad, readers map[int64][]int64) []SeatWorkShare {
	shares := make([]SeatWorkShare, 0, len(receivers))
	for _, receiver := range receivers {
		shares = append(shares, SeatWorkShare{Receiver: receiver})
	}
	for _, request := range work.Requests {
		index := slices.IndexFunc(shares, func(share SeatWorkShare) bool {
			return !request.IsBeforeLink || slices.Contains(readers[request.MessageID], share.Receiver.SessionID)
		})
		if index >= 0 {
			shares[index].Work.Requests = append(shares[index].Work.Requests, request)
		}
	}
	if len(shares) > 0 {
		shares[0].Work.Threads = work.Threads
	}
	return shares
}

func (work SeatWork) ReadableIn(reads map[int64]bool) SeatWork {
	requests := slices.DeleteFunc(slices.Clone(work.Requests), func(request SeatWorkRequest) bool { return !reads[request.ThreadID] })
	threads := slices.DeleteFunc(slices.Clone(work.Threads), func(thread SeatWorkThread) bool { return !reads[thread.ThreadID] })
	return SeatWork{Requests: requests, Threads: threads, Others: len(work.Requests) - len(requests) + len(work.Threads) - len(threads)}
}

func (work SeatWork) ThreadIDs() []int64 {
	var threadIDs []int64
	for _, request := range work.Requests {
		threadIDs = append(threadIDs, request.ThreadID)
	}
	for _, thread := range work.Threads {
		threadIDs = append(threadIDs, thread.ThreadID)
	}
	return slices.Compact(slices.Sorted(slices.Values(threadIDs)))
}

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
	if work.Others > 0 {
		parts = append(parts, welcomeCounted(work.Others, "item")+" in threads that you cannot read")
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
	if work.Others > 0 {
		line += fmt.Sprintf(" %s not passed to you: closed with its session.", welcomeCounted(work.Others, "other open request"))
	}
	if len(work.Threads) > 0 {
		numbers := make([]string, 0, len(work.Threads))
		for _, thread := range work.Threads {
			numbers = append(numbers, fmt.Sprintf("#%d", thread.ThreadID))
		}
		line += fmt.Sprintf(" It leaves %s (%s), which you may finish or close.", welcomeCounted(len(numbers), "open thread"), strings.Join(numbers, ", "))
	}
	return line
}
