package session

import (
	"testing"
	"time"
)

func TestCLIContractDeliveryBlocked(t *testing.T) {
	if got := deliveryBlockedToJSON(nil, nil); got != nil {
		t.Fatalf("expected nil for nil reason, got %v", got)
	}
	reason := "guard refused delivery"
	since := time.Date(2026, 12, 7, 13, 0, 0, 0, time.UTC)
	blocked := deliveryBlockedToJSON(&reason, &since)
	if blocked == nil {
		t.Fatalf("expected delivery_blocked, got nil")
	}
	if blocked.Reason != reason {
		t.Fatalf("reason=%v, want %q", blocked.Reason, reason)
	}
	if blocked.Since == nil {
		t.Fatalf("expected non-nil since timestamp")
	}
}
