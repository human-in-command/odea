package domain

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The golden file was written before the delivery and silent-event readers were
// typed: a line that no longer matches changes what is stored or delivered.
func TestTaskDeliveryAndSilentEventsKeepTheirResults(t *testing.T) {
	var out strings.Builder
	for _, p := range []TaskDeliveryPayload{
		{Status: TaskDeliveryStatusBlocked, Blocked: "a<b"},
		{Status: TaskDeliveryStatusDelivered, OutputJSON: []byte(`{"z":1,"a":"<x>"}`)},
	} {
		_, _, data := FormatTaskDeliveryMessage(p, 3, "ab12", "")
		fmt.Fprintf(&out, "delivery/%s\t%s\n", p.Status, data)
	}
	events := []string{"", "waiting_turn", "renamed", "document", "block_status", "block_remark", "document_remark",
		"effort", "end_warned", "goal", "invited", "other"}
	data := []string{``, `{`, `[1]`, `{}`, `{"session":null}`, `{"session":""}`, `{"access":1}`, `{"acces":false}`,
		`{"action":"ready"}`, `{"action":5}`, `{"files":0}`, `{"version":2}`, `{"block":1}`, `{"bloc":1}`, `{"block_id":1}`,
		`{"document":1}`, `{"document_id":1}`, `{"confirmed":true}`, `{"confirmed":"true"}`, `{"confirmed":false,"reconfirme":true}`,
		`{"successor":1}`, `{"credit":0}`, `{"by":"handoff"}`, `{"by":1,"cause":"credit_moved"}`, `{"cause":"credit_exhausted"}`, `{"cause":"x"}`}
	for _, event := range events {
		var silent []string
		for _, d := range data {
			if IsSilentSystemEvent(event, []byte(d)) {
				silent = append(silent, d)
			}
		}
		fmt.Fprintf(&out, "silent/%s\t%s\n", event, strings.Join(silent, " "))
	}

	want, err := os.ReadFile("testdata/event_data.golden")
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != string(want) {
		t.Errorf("event data differ, got:\n%s", out.String())
	}
}
