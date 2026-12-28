package operations

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestOperationsTimezoneFormatting(t *testing.T) {
	origNow := Now
	defer func() { Now = origNow }()

	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}

	Now = func() time.Time { return time.Date(2026, 7, 14, 23, 0, 0, 0, newYork) }
	if got := HM("2026-07-15T02:30:00Z", newYork); got != "22:30" {
		t.Fatalf("NY same-day midnight crossing = %q, want 22:30", got)
	}
	Now = func() time.Time { return time.Date(2026, 3, 8, 12, 0, 0, 0, newYork) }
	if got := HM("2026-03-08T06:30:00Z", newYork); got != "01:30" {
		t.Fatalf("NY pre-DST = %q, want 01:30", got)
	}
	if got := HM("2026-03-08T07:30:00Z", newYork); got != "03:30" {
		t.Fatalf("NY post-DST = %q, want 03:30", got)
	}
	if got := HumanTime("09:15", newYork); got != "2026-03-08T09:15:00-04:00" {
		t.Fatalf("NY HumanTime = %q, want 2026-03-08T09:15:00-04:00", got)
	}

	Now = func() time.Time { return time.Date(2026, 7, 15, 10, 0, 0, 0, tokyo) }
	if got := HM("2026-07-14T16:30:00Z", tokyo); got != "01:30" {
		t.Fatalf("Tokyo next-day = %q, want 01:30", got)
	}
	if got := HumanTime("09:15", tokyo); got != "2026-07-15T09:15:00+09:00" {
		t.Fatalf("Tokyo HumanTime = %q, want 2026-07-15T09:15:00+09:00", got)
	}

	Now = func() time.Time { return time.Date(2026, 11, 25, 19, 0, 0, 0, Paris) }
	msg := apiv3.MessagePageItem{ID: 1, CreatedAt: "2026-11-25T17:05:09Z", Kind: apiv3.MessageKindSystem, Content: "hi"}
	if got := Message(msg, Paris); got != "[#1 18:05] · hi" {
		t.Fatalf("Paris Message = %q, want [#1 18:05] · hi", got)
	}
}
