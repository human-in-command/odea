package domain

import (
	"strings"
	"testing"
	"time"
)

func TestWelcomeProfileClosedSetAndResolution(t *testing.T) {
	if len(AllWelcomeProfiles()) != 2 {
		t.Fatalf("AllWelcomeProfiles() len = %d, want 2", len(AllWelcomeProfiles()))
	}
	for _, p := range AllWelcomeProfiles() {
		if !p.Valid() {
			t.Errorf("profile %q should be valid", p)
		}
	}
	if WelcomeProfile("other").Valid() {
		t.Errorf("unknown profile should not be valid")
	}

	cases := []struct {
		name           string
		kind           WelcomeBirthKind
		hasHumanThread bool
		want           WelcomeProfile
	}{
		{"launched without human thread", WelcomeBirthLaunched, false, WelcomeProfileWorker},
		{"launched with human thread", WelcomeBirthLaunched, true, WelcomeProfileFull},
		{"manual without human thread", WelcomeBirthManual, false, WelcomeProfileFull},
		{"manual with human thread", WelcomeBirthManual, true, WelcomeProfileFull},
		{"resumed without human thread", WelcomeBirthResumed, false, WelcomeProfileFull},
		{"successor without human thread", WelcomeBirthSuccessor, false, WelcomeProfileFull},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveWelcomeProfile(WelcomeBirth{Kind: tc.kind}, tc.hasHumanThread)
			if got != tc.want {
				t.Errorf("ResolveWelcomeProfile(%q, %v) = %q, want %q", tc.kind, tc.hasHumanThread, got, tc.want)
			}
		})
	}
}

func TestWelcomeSheetWorkerProfile(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 30, 0, 0, time.UTC)
	data := baseTestWelcomeData(now)
	data.Birth = WelcomeBirth{
		Kind:   WelcomeBirthLaunched,
		Action: ptrInt64(99),
		Signer: "lead@workstation",
		Thread: &WelcomeBirthThread{ID: 77, Subject: "Task #77", Participant: true},
	}
	data.HasHumanThread = false
	data.Threads = WelcomeThreads{
		Items: []WelcomeFreshThread{
			{ID: 77, Subject: "Task #77", Type: "closed", LastActivityAt: now.Add(-10 * time.Minute)},
		},
		Total: 1,
	}
	data.Requests = WelcomeRequests{
		Items: []WelcomeRequestItem{
			{ID: 501, Thread: WelcomeRequestThread{ID: 77, Subject: "Task #77"}, From: "lead@workstation", Ago: "5 min ago", State: "received"},
		},
		Total: 1,
	}
	ApplyWelcomeProfile(&data)

	if data.Profile != WelcomeProfileWorker {
		t.Fatalf("Profile = %q, want %q", data.Profile, WelcomeProfileWorker)
	}

	out := RenderWelcomeSheet(data, now)

	forbidden := []string{
		"Ask Owner",
		"odea ask",
		"--confidence",
		"--stakes",
		"odea spawn",
		"odea terminate",
		"odea projects",
		"[[thread:T|label]]",
		"--choices",
	}
	for _, bad := range forbidden {
		if strings.Contains(out, bad) {
			t.Errorf("worker sheet must omit %q, got:\n%s", bad, out)
		}
	}

	required := []string{
		"Odea — you are claude@workstation",
		"Origin: spawned by lead@workstation",
		"Who commands, in order:",
		`Fresh threads (1): "Task #77" (#77)`,
		"Waiting on you (1): request #501",
		"odea status",
		`"Done."`,
		"odea whoami",
		"Main commands (all of them: odea help):",
		"  odea threads —",
		"  odea read <thread>",
		"  odea recall <thread>",
		"  odea search <words>",
		"  odea file <target>",
		"  odea status <message>",
		"  odea write <thread>",
		"Write (text as is):",
		"odea write <id> <<'EOF'",
		"Your launcher: what is for the human goes through lead@workstation",
		"Finishing: when you have delivered what your brief asks",
		"A spawn brief is not a request: do not call `odea status` on it",
		"Never post an empty acknowledgment",
	}
	for _, want := range required {
		if !strings.Contains(out, want) {
			t.Errorf("worker sheet missing %q, got:\n%s", want, out)
		}
	}
}

func TestWelcomeSheetWorkerShortOmitsDirectoryPrompt(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 30, 0, 0, time.UTC)
	data := baseTestWelcomeData(now)
	data.Short = true
	data.Birth = WelcomeBirth{
		Kind:   WelcomeBirthLaunched,
		Signer: "lead@workstation",
	}
	data.HasHumanThread = false
	ApplyWelcomeProfile(&data)

	out := RenderWelcomeSheet(data, now)
	if strings.Contains(out, "odea projects") {
		t.Errorf("short worker sheet must omit odea projects prompt, got:\n%s", out)
	}
	if !strings.Contains(out, "Commands: odea help.") {
		t.Errorf("short worker sheet must keep odea help pointer, got:\n%s", out)
	}
}

func TestWelcomeSheetFullProfileForLaunchedWithHumanAndManualWithoutHuman(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 30, 0, 0, time.UTC)

	t.Run("launched with human thread gets full sheet", func(t *testing.T) {
		data := baseTestWelcomeData(now)
		data.Birth = WelcomeBirth{Kind: WelcomeBirthLaunched, Signer: "lead@workstation"}
		data.HasHumanThread = true
		ApplyWelcomeProfile(&data)

		out := RenderWelcomeSheet(data, now)
		for _, want := range []string{"Ask Owner", "odea ask", "--confidence", "--stakes", "odea spawn", "odea terminate", "odea projects"} {
			if !strings.Contains(out, want) {
				t.Errorf("full sheet missing %q", want)
			}
		}
	})

	t.Run("manual without human thread gets full sheet", func(t *testing.T) {
		data := baseTestWelcomeData(now)
		data.Birth = WelcomeBirth{Kind: WelcomeBirthManual}
		data.HasHumanThread = false
		ApplyWelcomeProfile(&data)

		out := RenderWelcomeSheet(data, now)
		for _, want := range []string{"Ask Owner", "odea ask", "--confidence", "--stakes", "odea spawn", "odea terminate", "odea projects"} {
			if !strings.Contains(out, want) {
				t.Errorf("full sheet missing %q", want)
			}
		}
	})
}
