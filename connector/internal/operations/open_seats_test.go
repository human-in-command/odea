package operations

import (
	"testing"

	"odea/shared/apiv3"
)

func TestOpenSeatsFollowTheAnswer(t *testing.T) {
	if got := appendOpenSeats("nobody", nil); got != "nobody" {
		t.Errorf("without a seat: %q", got)
	}
	got := appendOpenSeats("no projects", []apiv3.OpenSeatEntry{
		{Address: "crew:9/billing", Seat: "billing", SeatName: "Billing", CrewName: "Shop", StructurePurpose: "Answers\ncustomers"},
		{Address: "crew:9/lead", Seat: "lead", SeatName: "Lead", CrewName: "Shop"},
	})
	want := "no projects\n\nSeats you can open a thread with (odea open \"<subject>\" --with <address>)\n  crew:9/billing — Billing, crew Shop: Answers customers\n  crew:9/lead — Lead, crew Shop"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
