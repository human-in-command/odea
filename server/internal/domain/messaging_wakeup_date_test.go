package domain

import (
	"testing"
	"time"
)

func TestWakeupDatedClockRefusesDatesThatDoNotExist(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, loc)

	atCases := []struct {
		raw  string
		want time.Time
		ok   bool
	}{
		{"31/02 09:00", time.Time{}, false},
		{"31/04 09:00", time.Time{}, false},
		{"29/02 09:00", time.Time{}, false},
		{"31/02/2027 09:00", time.Time{}, false},
		{"15/01/27 09:00", time.Time{}, false},
		{"15/01/2027 09:00", time.Date(2027, 1, 15, 9, 0, 0, 0, loc), true},
		{"31/12 09:00", time.Date(2027, 12, 31, 9, 0, 0, 0, loc), true},
		{"01/01 09:00", time.Date(2028, 1, 1, 9, 0, 0, 0, loc), true},
		{"29/02/2028 09:00", time.Date(2028, 2, 29, 9, 0, 0, 0, loc), true},
	}
	for _, atCase := range atCases {
		t.Run("at_"+atCase.raw, func(t *testing.T) {
			res, ref := ParseWakeupScheduleSpec(WakeupScheduleSpec{At: atCase.raw, Location: loc}, now)
			if !atCase.ok {
				if ref == nil {
					t.Fatalf("at %q accepted at %v, want refusal", atCase.raw, res.FirstFireAt)
				}
				return
			}
			if ref != nil {
				t.Fatalf("at %q refused: %v", atCase.raw, ref)
			}
			if !res.FirstFireAt.Equal(atCase.want) {
				t.Fatalf("at %q = %v, want %v", atCase.raw, res.FirstFireAt, atCase.want)
			}
		})
	}

	leapNow := time.Date(2028, 3, 1, 10, 0, 0, 0, loc)
	if _, ref := ParseWakeupScheduleSpec(WakeupScheduleSpec{At: "29/02 09:00", Location: loc}, leapNow); ref == nil {
		t.Fatal("at 29/02 after the 2028 leap day accepted, want refusal: the next 29 February is in 2029")
	}

	untilCases := []struct {
		raw  string
		want time.Time
		ok   bool
	}{
		{"31/02", time.Time{}, false},
		{"31/02 18:00", time.Time{}, false},
		{"29/02", time.Time{}, false},
		{"31/02/2027", time.Time{}, false},
		{"15/01/27", time.Time{}, false},
		{"15/01/2027", time.Date(2027, 1, 15, 23, 59, 59, 0, loc), true},
		{"31/12", time.Date(2027, 12, 31, 23, 59, 59, 0, loc), true},
		{"29/02/2028", time.Date(2028, 2, 29, 23, 59, 59, 0, loc), true},
	}
	for _, untilCase := range untilCases {
		t.Run("until_"+untilCase.raw, func(t *testing.T) {
			res, ref := ParseWakeupScheduleSpec(WakeupScheduleSpec{
				In:            "30m",
				EveryInterval: "1d",
				Until:         untilCase.raw,
				Location:      loc,
			}, now)
			if !untilCase.ok {
				if ref == nil {
					t.Fatalf("until %q accepted ending %v, want refusal", untilCase.raw, res.EndsAt)
				}
				return
			}
			if ref != nil {
				t.Fatalf("until %q refused: %v", untilCase.raw, ref)
			}
			if !res.EndsAt.Equal(untilCase.want) {
				t.Fatalf("until %q ends %v, want %v", untilCase.raw, res.EndsAt, untilCase.want)
			}
		})
	}
}
