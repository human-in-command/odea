package delivery

import (
	"strings"
	"testing"
)

func TestFormatForIncomingRequestFooter(t *testing.T) {
	base := Message{
		ID:      "42",
		Thread:  "35",
		Author:  "demo-agent@host-a",
		Content: "Please implement this.",
		Request: &MessageRequest{Present: true, ForMe: true},
	}

	cases := []struct {
		name       string
		access     string
		powershell bool
		wantLine1  string
		wantLine2  string
	}{
		{
			name:      "commande heredoc",
			access:    "commande",
			wantLine1: "If the work will take time: odea status 42 in_progress [--eta <min>]",
			wantLine2: "To answer and close the request: odea write 35 --reply-to 42 <<'EOF' … EOF — then end your turn with \"Done.\"",
		},
		{
			name:       "commande powershell",
			access:     "commande",
			powershell: true,
			wantLine1:  "If the work will take time: odea status 42 in_progress [--eta <min>]",
			wantLine2:  "To answer and close the request (PowerShell, UTF-8 file): odea write 35 --reply-to 42 --text-file <path> — then end your turn with \"Done.\"",
		},
		{
			name:      "api",
			access:    "api",
			wantLine1: "If the work will take time: POST /api/v3/requests/42/status {\"state\": \"in_progress\"}",
			wantLine2: "To answer and close the request: POST /api/v3/threads/35/messages {\"content\": \"…\", \"reply_to\": 42} (X-Odea-Token headers of the token file + X-Odea-Session) — then end your turn with \"Done.\"",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatFor(base, false, true, tc.access, tc.powershell)
			want := "\n" + tc.wantLine1 + "\n" + tc.wantLine2
			if !strings.HasSuffix(got, want) {
				t.Errorf("FormatFor(%s) =\n%q\nwant suffix:\n%q", tc.name, got, want)
			}
		})
	}

	t.Run("footer false omits footer", func(t *testing.T) {
		got := FormatFor(base, false, false, "commande", false)
		if !strings.HasSuffix(got, "\nPlease implement this.") {
			t.Errorf("footer=false added unexpected suffix: %q", got)
		}
	})

	t.Run("non-request unchanged", func(t *testing.T) {
		msg := base
		msg.Request = nil
		got := FormatFor(msg, false, true, "commande", false)
		if !strings.Contains(got, "Answer in the thread: odea write 35 <<'EOF' … EOF") {
			t.Errorf("non-request footer changed: %q", got)
		}
	})

	t.Run("request not for me unchanged", func(t *testing.T) {
		msg := base
		msg.Request = &MessageRequest{Present: true, ForMe: false}
		got := FormatFor(msg, false, true, "commande", false)
		if !strings.Contains(got, "Answer in the thread: odea write 35 <<'EOF' … EOF") {
			t.Errorf("request not for me footer changed: %q", got)
		}
	})

	t.Run("announcement unchanged", func(t *testing.T) {
		msg := base
		msg.Request = &MessageRequest{
			Present:      true,
			ForMe:        true,
			Announcement: &MessageAnnouncement{State: "open"},
		}
		got := FormatFor(msg, false, true, "commande", false)
		if !strings.Contains(got, "If it concerns you: odea take 42") {
			t.Errorf("announcement footer changed: %q", got)
		}
	})
}
