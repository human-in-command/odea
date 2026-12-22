package connector

import (
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/shared/apiv3"
)

func loadMinutes(n int) []apiv3.MachineLoadMinute {
	count := 4
	out := make([]apiv3.MachineLoadMinute, n)
	for i := range out {
		at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Minute)
		out[i] = apiv3.MachineLoadMinute{Minute: at.Format(time.RFC3339), CPUCount: &count}
	}
	return out
}

func TestLoadOutbox(t *testing.T) {
	var answer error
	var sent []int
	var journal []string
	o := &loadOutbox{
		log: func(l string) { journal = append(journal, l) },
		put: func(b apiv3.MachineLoadBatchRequest) error {
			sent = append(sent, len(b.Minutes))
			return answer
		},
	}
	now := time.Date(2026, 3, 1, 13, 0, 0, 0, time.UTC)

	o.add([]apiv3.MachineLoadMinute{{Minute: "2026-03-01T11:00:00Z"}})
	o.send(now)
	if len(sent) != 0 {
		t.Fatal("a minute without any value is not sent")
	}

	answer = &api.Unreachable{Reason: "no network"}
	o.add(loadMinutes(70))
	o.send(now)
	o.send(now)
	if len(o.pending) != apiv3.MachineLoadBatchMax || o.pending[0].Minute != "2026-03-01T12:10:00Z" {
		t.Fatalf("an absent server keeps the last hour: %d from %s", len(o.pending), o.pending[0].Minute)
	}
	if len(journal) != 1 {
		t.Errorf("one line for an outage: %q", journal)
	}

	answer = nil
	o.send(now)
	if len(o.pending) != 0 || len(journal) != 2 {
		t.Errorf("sent after the outage: %d pending, %q", len(o.pending), journal)
	}

	answer = &api.Refusal{Code: 400}
	o.add(loadMinutes(2))
	o.send(now)
	if len(o.pending) != 0 {
		t.Error("a refused batch is dropped")
	}

	answer = &api.Refusal{Code: 500}
	o.add(loadMinutes(2))
	o.send(now)
	if len(o.pending) != 2 {
		t.Error("a server error keeps the batch")
	}
}

func TestLoadOutboxWithoutTheRoute(t *testing.T) {
	for _, code := range []int{404, 405} {
		calls, lines := 0, 0
		var answer error = &api.Refusal{Code: code}
		o := &loadOutbox{
			log: func(string) { lines++ },
			put: func(apiv3.MachineLoadBatchRequest) error { calls++; return answer },
		}
		now := time.Date(2026, 3, 1, 13, 0, 0, 0, time.UTC)
		o.add(loadMinutes(1))
		for i := range 121 { // two hours of minutes
			o.send(now.Add(time.Duration(i) * time.Minute))
		}
		if calls != 3 || lines != 1 || len(o.pending) != 1 {
			t.Errorf("%d: %d calls, %d lines, %d pending", code, calls, lines, len(o.pending))
		}
		answer = nil
		o.send(now.Add(3 * time.Hour))
		if len(o.pending) != 0 {
			t.Errorf("%d: not sent once the route exists", code)
		}
	}
}
