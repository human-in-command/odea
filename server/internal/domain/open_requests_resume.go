package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

type OpenRequestResume struct {
	ID         int64
	ThreadID   int64
	ThreadRank int
	State      apiv3.WelcomeRequestState
	At         time.Time
	Author     string
	Human      bool
	Content    string
	Options    []string
}

const openRequestsMaxPointers = 20

func OpenRequestState(started, received bool) apiv3.WelcomeRequestState {
	switch {
	case started:
		return WelcomeRequestStateInProgress
	case received:
		return WelcomeRequestStateReceived
	}
	return WelcomeRequestStatePending
}

func SortOpenRequestsResume(requests []OpenRequestResume) {
	rank := func(req OpenRequestResume) int {
		switch req.State {
		case WelcomeRequestStateInProgress:
			return 0
		case WelcomeRequestStateReceived:
			return 1
		}
		return 2
	}
	human := func(req OpenRequestResume) int {
		if req.Human {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(requests, func(left, right OpenRequestResume) int {
		return cmp.Or(cmp.Compare(rank(left), rank(right)), cmp.Compare(human(left), human(right)),
			cmp.Compare(left.ThreadRank, right.ThreadRank), cmp.Compare(right.ID, left.ID))
	})
}

type openRequestForms struct {
	full, pointer           []string
	fullRunes, pointerRunes int
}

func RenderOpenRequestsResume(
	requests []OpenRequestResume, budget int, threadHeader func(threadID int64) string,
) (lines []string, inFull map[int64]bool, cut bool) {
	sorted := slices.Clone(requests)
	SortOpenRequestsResume(sorted)
	forms := make([]openRequestForms, len(sorted))
	for i, req := range sorted {
		form := openRequestForms{full: openRequestFullLines(req), pointer: []string{openRequestPointerLine(req)}}
		header := 0
		if threadHeader != nil {
			header = openRequestRunes([]string{threadHeader(req.ThreadID)})
		}
		form.fullRunes, form.pointerRunes = openRequestRunes(form.full)+header, openRequestRunes(form.pointer)+header
		forms[i] = form
	}
	moreRunes := openRequestRunes([]string{openRequestsMoreLine(len(sorted))})

	inFull = map[int64]bool{}
	shown := map[int64][]string{}
	var threads []OpenRequestResume
	used, pointers, more := 0, 0, 0
	for i, req := range sorted {
		form := forms[i]
		header := 0
		if threadHeader != nil && shown[req.ThreadID] != nil {
			header = openRequestRunes([]string{threadHeader(req.ThreadID)})
		}
		full, pointer := form.fullRunes-header, form.pointerRunes-header
		spare := 0
		if i < len(sorted)-1 {
			spare = moreRunes
		}
		var entry []string
		switch {
		case used+full+spare+openRequestsReserve(forms[i+1:], openRequestsMaxPointers-pointers) <= budget:
			entry, used = form.full, used+full
			inFull[req.ID] = true
		case pointers < openRequestsMaxPointers && used+pointer+spare <= budget:
			entry, used, pointers = form.pointer, used+pointer, pointers+1
			cut = true
		case used+full+spare <= budget:
			entry, used = form.full, used+full
			inFull[req.ID] = true
		default:
			more++
			cut = true
			continue
		}
		if shown[req.ThreadID] == nil {
			threads = append(threads, req)
		}
		shown[req.ThreadID] = append(shown[req.ThreadID], entry...)
	}
	slices.SortStableFunc(threads, func(left, right OpenRequestResume) int { return cmp.Compare(left.ThreadRank, right.ThreadRank) })
	for _, head := range threads {
		if threadHeader != nil {
			lines = append(lines, threadHeader(head.ThreadID))
		}
		lines = append(lines, shown[head.ThreadID]...)
	}
	if more > 0 {
		lines = append(lines, openRequestsMoreLine(more))
	}
	return lines, inFull, cut
}

func openRequestsReserve(rest []openRequestForms, names int) int {
	costs := make([]int, len(rest))
	for i, form := range rest {
		costs[i] = min(form.fullRunes, form.pointerRunes)
	}
	slices.SortFunc(costs, func(left, right int) int { return cmp.Compare(right, left) })
	total := 0
	for _, cost := range costs[:min(len(costs), max(names, 0))] {
		total += cost
	}
	return total
}

func openRequestRunes(lines []string) int {
	total := 0
	for _, line := range lines {
		total += utf8.RuneCountInString(line) + 1
	}
	return total
}

func openRequestLabel(req OpenRequestResume) string {
	author, _ := foldMemoryRecallText(req.Author, memoryRecallAuthorRunes)
	if req.Human {
		author += " (human)"
	}
	return fmt.Sprintf("request #%d (%s, %s, from %s)", req.ID, req.State, req.At.UTC().Format("2006-01-02 15:04"), author)
}

func openRequestBody(req OpenRequestResume) string {
	body := strings.TrimRight(strings.ReplaceAll(req.Content, "\r\n", "\n"), "\n")
	if len(req.Options) > 0 {
		body += "\nOptions:\n- " + strings.Join(req.Options, "\n- ")
	}
	return body
}

func openRequestFullLines(req OpenRequestResume) []string {
	return []string{"--- " + openRequestLabel(req), openRequestBody(req), fmt.Sprintf("--- end of request #%d", req.ID)}
}

func openRequestPointerLine(req OpenRequestResume) string {
	return fmt.Sprintf("- %s: %d characters, not copied here, read it before acting on it: odea show-request %d",
		openRequestLabel(req), utf8.RuneCountInString(openRequestBody(req)), req.ID)
}

func openRequestsMoreLine(count int) string {
	return fmt.Sprintf("+%d more: odea requests", count)
}

func renderMemoryRecallOpenRequests(requests []OpenRequestResume, budget int) (memoryRecallPart, map[int64]bool) {
	if len(requests) == 0 {
		return memoryRecallPart{}, nil
	}
	title := "Open requests waiting for you, verbatim:"
	titleRunes := utf8.RuneCountInString(title) + 1
	lines, inFull, cut := RenderOpenRequestsResume(requests, budget-titleRunes, nil)
	return memoryRecallPart{
		lines: append([]string{title}, lines...),
		runes: titleRunes + openRequestRunes(lines),
		cut:   cut,
	}, inFull
}

func openRequestIDs(requests []OpenRequestResume) []int64 {
	ids := make([]int64, len(requests))
	for i, req := range requests {
		ids[i] = req.ID
	}
	slices.SortFunc(ids, func(left, right int64) int { return cmp.Compare(right, left) })
	return ids
}
