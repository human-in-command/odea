package domain

import (
	"strings"
	"testing"
)

func TestASeatedSessionIsRemindedOfWhatWaitsElsewhere(t *testing.T) {
	t.Parallel()
	var many []SeatWorkRequest
	for id := int64(1); id <= 12; id++ {
		many = append(many, SeatWorkRequest{MessageID: id, ThreadID: 40})
	}
	here, there := SeatWorkRequest{MessageID: 12, ThreadID: 3}, SeatWorkRequest{MessageID: 15, ThreadID: 4}
	for _, tc := range []struct {
		name     string
		requests []SeatWorkRequest
		want     []string
	}{
		{"nothing waits", nil, nil},
		{"only in the thread it writes in", []SeatWorkRequest{here}, nil},
		{"one elsewhere", []SeatWorkRequest{here, there}, []string{"request #15 in thread 4", "odea write 4 --reply-to 15", "Without an answer, it goes up."}},
		{"many elsewhere", many, []string{"request #1 in thread 40 still waits for you, and 11 more in other threads:", "odea write 40 --reply-to 1", "Without an answer, they go up."}},
	} {
		got := SeatRequestsReminder(tc.requests, 3)
		if len(got) != min(len(tc.want), 1) {
			t.Fatalf("%s: %+v", tc.name, got)
		}
		for _, part := range tc.want {
			if got[0].Rule != ConductRuleOpenRequests || !strings.Contains(got[0].Line, part) {
				t.Errorf("%s: %+v lacks %q", tc.name, got[0], part)
			}
		}
	}
}
