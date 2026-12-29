package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func openRequest(id int64, content string) OpenRequestResume {
	return OpenRequestResume{ID: id, ThreadID: 7, State: WelcomeRequestStatePending, At: memoryRecallT0, Author: "dev@laptop", Content: content}
}

func TestSortOpenRequestsResumeByStateHumanThreadThenNewest(t *testing.T) {
	t.Parallel()
	requests := []OpenRequestResume{openRequest(1, ""), openRequest(2, ""), openRequest(3, ""), openRequest(4, ""), openRequest(5, ""), openRequest(6, "")}
	requests[0].State = WelcomeRequestStateInProgress
	requests[1].State = WelcomeRequestStateReceived
	requests[2].Human = true
	requests[4].ThreadRank = 1
	SortOpenRequestsResume(requests)
	var got []int64
	for _, x := range requests {
		got = append(got, x.ID)
	}
	if want := []int64{1, 2, 3, 6, 4, 5}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
}

func TestOpenRequestState(t *testing.T) {
	t.Parallel()
	for want, got := range map[WelcomeRequestState]WelcomeRequestState{
		WelcomeRequestStateInProgress: OpenRequestState(true, true),
		WelcomeRequestStateReceived:   OpenRequestState(false, true),
		WelcomeRequestStatePending:    OpenRequestState(false, false),
	} {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestRenderOpenRequestsResumeKeepsLineBreaksAndOptions(t *testing.T) {
	t.Parallel()
	body := "# Title\r\n\r\n- one\r\n  - two\r\n\r\n```\r\ncode  here\r\n```\r\n"
	request := openRequest(12, body)
	request.Options, request.Human = []string{"Yes", "No"}, true
	lines, inFull, cut := RenderOpenRequestsResume([]OpenRequestResume{request}, 8000, nil)
	text := strings.Join(lines, "\n")
	want := "--- request #12 (pending, 2026-12-22 08:00, from dev@laptop (human))\n" +
		"# Title\n\n- one\n  - two\n\n```\ncode  here\n```\nOptions:\n- Yes\n- No\n--- end of request #12"
	if text != want || !inFull[12] || cut {
		t.Fatalf("cut %v, in full %v:\n%s", cut, inFull, text)
	}
}

func TestRenderOpenRequestsResumeNeverCutsABodyUnderSaturation(t *testing.T) {
	t.Parallel()
	const budget = 8000
	var requests []OpenRequestResume
	for i := range 30 {
		requests = append(requests, openRequest(int64(100+i), "start "+strings.Repeat("x", 9000)+" end"))
	}
	requests = append(requests, openRequest(200, "small one"))
	lines, inFull, cut := RenderOpenRequestsResume(requests, budget, nil)
	text := strings.Join(lines, "\n")
	if n := utf8.RuneCountInString(text) + 1; n > budget {
		t.Fatalf("%d runes over %d", n, budget)
	}
	if !cut || !inFull[200] || len(inFull) != 1 || strings.Contains(text, "xxxx") {
		t.Fatalf("cut %v, in full %v:\n%s", cut, inFull, text)
	}
	if n := strings.Count(text, "odea show-request "); n != openRequestsMaxPointers {
		t.Fatalf("%d pointers:\n%s", n, text)
	}
	for _, want := range []string{
		"- request #129 (pending, 2026-12-22 08:00, from dev@laptop): 9010 characters",
		"odea show-request 129", "\n+10 more: odea requests",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestRenderOpenRequestsResumeStaysUnderBudgetWhateverTheSizes(t *testing.T) {
	t.Parallel()
	var requests []OpenRequestResume
	for i := range 300 {
		request := openRequest(int64(i+1), strings.Repeat("é", i*37%900))
		request.ThreadID, request.ThreadRank = int64(i%9), i%9
		requests = append(requests, request)
	}
	for _, budget := range []int{0, 50, 500, 4000, 12000} {
		lines, inFull, _ := RenderOpenRequestsResume(requests, budget, func(id int64) string { return fmt.Sprintf("### Thread #%d", id) })
		if n := openRequestRunes(lines); n > budget && budget >= 50 {
			t.Errorf("budget %d: %d runes", budget, n)
		}
		text := strings.Join(lines, "\n")
		for id := range inFull {
			if !strings.Contains(text, fmt.Sprintf("\n%s\n--- end of request #%d", openRequestBody(requests[id-1]), id)) {
				t.Errorf("budget %d: request %d is not whole", budget, id)
			}
		}
	}
}
