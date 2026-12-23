package domain

import "testing"

func TestIsFirstThread(t *testing.T) {
	t.Parallel()
	if !IsFirstThread(false) {
		t.Error("no thread yet: IsFirstThread(false) = false, want true")
	}
	if IsFirstThread(true) {
		t.Error("a thread already exists: IsFirstThread(true) = true, want false")
	}
}

func TestLaunchMachineBlocker(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		alive         bool
		installations int
		awaiting      bool
		hasOffer      bool
		want          LaunchBlockerReason
	}{
		{"connected, no agent installed", true, 0, false, false, LaunchBlockerConnectedNoAgent},
		{"connected, tools unaccepted", true, 2, false, false, LaunchBlockerConnectedNoTool},
		{"connected, a tool waits for consent", true, 2, true, false, LaunchBlockerConnectedConsent},
		{"waits for consent, another tool offered", true, 2, true, true, ""},
		{"connected with an offer", true, 0, false, true, ""},
		{"offline, no agent", false, 0, false, false, ""},
		{"offline, waits for consent", false, 2, true, false, ""},
	}
	for _, tc := range cases {
		if got := LaunchMachineBlocker(tc.alive, tc.installations, tc.awaiting, tc.hasOffer); got != tc.want {
			t.Errorf("%s: LaunchMachineBlocker(%v, %d, %v, %v) = %q, want %q", tc.name, tc.alive, tc.installations, tc.awaiting, tc.hasOffer, got, tc.want)
		}
	}
}
