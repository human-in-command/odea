package domain

import "testing"

func TestSeatAddressRoundTrips(t *testing.T) {
	address := SeatAddress(9, "billing")
	if address != "crew:9/billing" {
		t.Fatalf("SeatAddress = %q, want crew:9/billing", address)
	}
	parsed, ok := ParseSeatAddress(address)
	if !ok || parsed != (AddressedSeat{CrewID: 9, Key: "billing"}) {
		t.Fatalf("ParseSeatAddress(%q) = %+v, %v", address, parsed, ok)
	}
}

func TestParseSeatAddressRefusesWhatIsNotASeat(t *testing.T) {
	for _, address := range []string{
		"", "billing@crew-9", "agent@machine", "agent@machine#ab12", "crew:9", "crew:9/",
		"crew:0/billing", "crew:-1/billing", "crew:09/billing", "crew:x/billing",
		"crew:9/bill ing", "crew:9/a/b", "crew:9/a@b", "crew:9/a#b", "crew:9/a:b", "CREW:9/billing",
	} {
		if _, ok := ParseSeatAddress(address); ok {
			t.Errorf("ParseSeatAddress(%q) accepted, want refused", address)
		}
	}
}
