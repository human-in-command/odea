package domain

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestStructureTextRoundTrip(t *testing.T) {
	written := supportStructure()
	written.Layout = &StructureLayout{
		Seats:   map[SeatKey]SheetPosition{"desk": {X: 12.5, Y: -3}},
		Threads: map[PlanThreadKey]SheetPosition{"invoice": {X: 0, Y: 40}},
	}
	text, err := WriteStructureText(written)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	for _, want := range []string{`"total": "unlimited"`, `"answer_within": "2h"`, `"after": "1d2h"`, `"every": "1h30m"`, "<late>"} {
		if !bytes.Contains(text, []byte(want)) {
			t.Errorf("the text lacks %q:\n%s", want, text)
		}
	}
	read, refusal := ReadStructureText(text)
	if refusal != nil {
		t.Fatalf("read: %s", refusal.Why)
	}
	if !reflect.DeepEqual(read, written) {
		t.Errorf("read back\n%+v\nwant\n%+v", read, written)
	}
}

func TestReadStructureText(t *testing.T) {
	read, refusal := ReadStructureText([]byte(`{"plan":{"seats":[{"key":"desk","held_by":"unlimited"}]}}`))
	if refusal != nil {
		t.Fatalf("read: %s", refusal.Why)
	}
	seat := read.Plan.Seats[0]
	if !seat.HeldBy.Unlimited || seat.AnswerWithin != SeatAnswerWithinDefault {
		t.Errorf("seat = %+v", seat)
	}
	for name, text := range map[string]string{
		"not JSON":      "seats: []",
		"unknown field": `{"plan":{"seats":[{"key":"desk","colour":"red"}]}}`,
		"number as key": `{"plan":{"seats":[{"key":12}]}}`,
		"bad count":     `{"plan":{"seats":[{"held_by":"many"}]}}`,
		"bad duration":  `{"plan":{"seats":[{"answer_within":"soon"}]}}`,
		"fraction":      `{"plan":{"seats":[{"sessions_under":1.5}]}}`,
		"zero duration": `{"plan":{"seats":[{"answer_within":"0m"}]}}`,
		"two texts":     `{} {}`,
	} {
		if _, refusal := ReadStructureText([]byte(text)); refusal == nil || !strings.Contains(refusal.Why, "cannot be read") {
			t.Errorf("%s: got %v", name, refusal)
		}
	}
}

func TestStructureLayoutDoesNotCount(t *testing.T) {
	structure := supportStructure()
	structure.Layout = &StructureLayout{Seats: map[SeatKey]SheetPosition{"gone": {X: 1}}}
	if refusal := ValidateStructure(structure); refusal != nil {
		t.Fatalf("refused: %s", refusal.Why)
	}
}

func TestFillCrewName(t *testing.T) {
	if got := FillCrewName("Work of {name}, for {name} and {other}.", "Shop"); got != "Work of Shop, for Shop and {other}." {
		t.Errorf("got %q", got)
	}
}
