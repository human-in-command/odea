package domain

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func checkThreadRefusal(t *testing.T, got *Refusal, status int, code apiv3.RefusalCode) {
	t.Helper()
	if code == "" {
		if got != nil {
			t.Fatalf("unexpected refusal: %+v", got)
		}
		return
	}
	if got == nil || got.Status != status || got.Code != code {
		t.Fatalf("got %+v, want %d %s", got, status, code)
	}
}

func TestThreadStateClose(t *testing.T) {
	limit := strings.Repeat("界", apiv3.LineMaxLen)
	for _, tc := range []struct {
		name        string
		entry       ThreadStateEntry
		state, text string
		confirm     bool
		pending     int
		want        string
		status      int
		code        apiv3.RefusalCode
	}{
		{"required", ThreadStateFromAPI, ThreadStateOpen, "  ", false, 0, "", 422, apiv3.CodeInvalidField},
		{"optional", ThreadStateFromInterface, ThreadStateOpen, "  ", false, 0, "", 0, ""},
		{"limit", ThreadStateFromAPI, ThreadStateOpen, " " + limit + " ", false, 0, limit, 0, ""},
		{"too long", ThreadStateFromAPI, ThreadStateOpen, limit + "!", false, 0, "", 422, apiv3.CodeLineTooLong},
		{"pending", ThreadStateFromAPI, ThreadStateOpen, "done", false, 1, "", 409, apiv3.CodePendingRequests},
		{"confirmed", ThreadStateFromAPI, ThreadStateOpen, " done ", true, 1, "done", 0, ""},
		{"closed", ThreadStateFromAPI, ThreadStateClosed, "", false, 0, "", 409, apiv3.CodeAlreadyClosed},
		{"archived", ThreadStateFromAPI, ThreadStateArchived, "", false, 0, "", 409, apiv3.CodeThreadArchived},
		{"operator closed", ThreadStateFromInterface, ThreadStateClosed, "", false, 0, "", 409, apiv3.CodeThreadClosed},
		{"operator archived", ThreadStateFromInterface, ThreadStateArchived, "", false, 0, "", 409, apiv3.CodeThreadClosed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ref := ValidateThreadClose(tc.entry, Thread{State: tc.state}, tc.text, tc.confirm, tc.pending)
			checkThreadRefusal(t, ref, tc.status, tc.code)
			if got != tc.want {
				t.Errorf("conclusion = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestThreadStateReopen(t *testing.T) {
	limit := strings.Repeat("界", apiv3.LineMaxLen)
	for _, entry := range []ThreadStateEntry{ThreadStateFromAPI, ThreadStateFromInterface} {
		t.Run(string(entry), func(t *testing.T) {
			for state, code := range map[string]apiv3.RefusalCode{ThreadStateOpen: apiv3.CodeAlreadyOpen, ThreadStateArchived: apiv3.CodeThreadArchived} {
				_, ref := ValidateThreadReopen(entry, Thread{State: state}, "")
				checkThreadRefusal(t, ref, 409, code)
			}
			closed := Thread{State: ThreadStateClosed}
			for _, reason := range []string{"", limit, limit + "!"} {
				got, ref := ValidateThreadReopen(entry, closed, " "+reason+" ")
				if entry == ThreadStateFromAPI && reason == limit+"!" {
					checkThreadRefusal(t, ref, 422, apiv3.CodeLineTooLong)
					continue
				}
				if ref != nil || got != reason {
					t.Fatalf("reason = %q, refusal = %+v, want %q", got, ref, reason)
				}
			}
		})
	}
}

func TestThreadStateLines(t *testing.T) {
	decision := strings.Repeat("界", 500)
	for _, tc := range []struct {
		name                    string
		lines                   func(ThreadStateEntry, string) (string, string)
		entry                   ThreadStateEntry
		empty, fallback, prefix string
	}{
		{"close", ThreadCloseLines, ThreadStateFromAPI, "Thread closed: ", "", "Thread closed: "},
		{"operator close", ThreadCloseLines, ThreadStateFromInterface, "Thread closed by operator.", "Thread closed by operator", "Thread closed by operator: "},
		{"reopen", ThreadReopenLines, ThreadStateFromAPI, "Thread reopened.", "Thread reopened", "Thread reopened: "},
		{"operator reopen", ThreadReopenLines, ThreadStateFromInterface, "Thread reopened by operator.", "Thread reopened", "Thread reopened by operator: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if line, d := tc.lines(tc.entry, ""); line != tc.empty || d != tc.fallback {
				t.Errorf("empty input: got %q, %q", line, d)
			}
			for _, input := range []string{decision, decision + "!"} {
				if line, d := tc.lines(tc.entry, input); line != tc.prefix+input || d != decision {
					t.Errorf("unexpected content or decision: %q, %q", line, d)
				}
			}
		})
	}
}

func TestThreadStateRename(t *testing.T) {
	for _, s := range []string{"界世界", strings.Repeat("界", 200)} {
		got, ref := ValidateThreadRename(" " + s + " ")
		if got != s || ref != nil {
			t.Errorf("rename %q: got %q, %+v", s, got, ref)
		}
	}
	for _, s := range []string{" 界界 ", strings.Repeat("界", 201), "abc\rdef", "abc\ndef"} {
		_, ref := ValidateThreadRename(s)
		checkThreadRefusal(t, ref, 422, apiv3.CodeInvalidField)
	}
}

func TestThreadStateAccess(t *testing.T) {
	checkThreadRefusal(t, RefuseArchivedThreadAccess(ThreadStateArchived), 409, apiv3.CodeThreadArchived)
	checkThreadRefusal(t, ValidateThreadAccessChange(ThreadStateArchived, ThreadScopeTeam, ThreadAccessFree), 409, apiv3.CodeThreadArchived)
	for _, state := range []string{ThreadStateOpen, ThreadStateClosed} {
		checkThreadRefusal(t, RefuseArchivedThreadAccess(state), 0, "")
		checkThreadRefusal(t, ValidateThreadAccessChange(state, ThreadScopeTeam, ThreadAccessFree), 409, apiv3.CodeTeamAccess)
		checkThreadRefusal(t, ValidateThreadAccessChange(state, ThreadScopeTeam, ThreadAccessInvitation), 0, "")
		checkThreadRefusal(t, ValidateThreadAccessChange(state, ThreadScopePersonal, ThreadAccessFree), 0, "")
	}
}

func TestThreadStateEntryRequestRejectedLine(t *testing.T) {
	const base = "Join request for thread #42 was rejected"
	const prefix = base + ": "
	for reason, want := range map[string]string{"": base, "full": prefix + "full", strings.Repeat("界", 200): prefix + strings.Repeat("界", 200-len(prefix))} {
		if got := EntryRequestRejectedLine(42, reason); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
