package domain

import "testing"

func TestGatewayStateOf(t *testing.T) {
	cases := []struct {
		revoked, expired, activated bool
		want                        GatewayState
	}{
		{true, true, true, GatewayStateRevoked},
		{false, true, true, GatewayStateExpired},
		{false, false, true, GatewayStateActive},
		{false, false, false, GatewayStateToActivate},
	}
	for _, c := range cases {
		if got := GatewayStateOf(c.revoked, c.expired, c.activated); got != c.want {
			t.Errorf("GatewayStateOf(%v, %v, %v) = %q, want %q", c.revoked, c.expired, c.activated, got, c.want)
		}
	}
}

func TestGatewayHistoryWord(t *testing.T) {
	if got := GatewayHistoryWord(true); got != "tout" {
		t.Errorf("GatewayHistoryWord(true) = %q, want tout", got)
	}
	if got := GatewayHistoryWord(false); got != "depuis" {
		t.Errorf("GatewayHistoryWord(false) = %q, want depuis", got)
	}
}
