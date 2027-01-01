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
		{"one elsewhere", []SeatWorkRequest{here, there}, []string{"request #15 in thread 4", "odea write 4 --reply-to 15", "it goes to the seat above"}},
		{"many elsewhere", many, []string{"12 requests in other threads", "#5 in thread 40 (+7 more)", "they go to the seat above"}},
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
