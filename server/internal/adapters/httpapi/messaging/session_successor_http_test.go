package messaging

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestSessionRedirectsHTTPWire(t *testing.T) {
	t.Parallel()

	t.Run("empty redirects are omitted", func(t *testing.T) {
		t.Parallel()
		raw, err := json.Marshal(postMessagePayload{
			PendingDelivery:  []string{},
			RecipientsStatus: []recipientStatusJSON{},
			Reminders:        []conductReminderJSON{},
			SessionRedirects: domainRedirectsToV3(nil),
		})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "session_redirects") {
			t.Fatalf("unexpected session_redirects in %s", raw)
		}
	})

	t.Run("redirects serialize in post, thread, and invite payloads", func(t *testing.T) {
		t.Parallel()
		redirects := domainRedirectsToV3([]domain.SessionRedirect{{FromCode: "old1", ToCode: "new2"}})

		postRaw, err := json.Marshal(postMessagePayload{
			PendingDelivery:  []string{},
			RecipientsStatus: []recipientStatusJSON{},
			Reminders:        []conductReminderJSON{},
			SessionRedirects: redirects,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(postRaw), `"session_redirects":[{"from_code":"old1","to_code":"new2"}]`) {
			t.Fatalf("post payload missing session_redirects: %s", postRaw)
		}

		thJSON := threadJSON{
			ID:               12,
			Type:             "closed",
			Subject:          "Test",
			State:            domain.ThreadStateOpen,
			Scope:            domain.ThreadScopePersonal,
			Access:           domain.ThreadAccessInvitation,
			TeamVisibility:   "team",
			CreatedAt:        "2026-12-26T12:00:00Z",
			LastActivityAt:   "2026-12-26T12:00:00Z",
			Participants:     []httpx.ParticipantJSON{},
			SessionRedirects: redirects,
		}
		thRaw, err := json.Marshal(thJSON)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(thRaw), `"session_redirects":[{"from_code":"old1","to_code":"new2"}]`) {
			t.Fatalf("thread payload missing session_redirects: %s", thRaw)
		}

		invRaw, err := json.Marshal(inviteAddedPayload{
			Added:            true,
			ThreadID:         12,
			Participant:      httpx.ParticipantJSON{},
			Thread:           thJSON,
			SessionRedirects: []apiv3.SessionRedirect{{FromCode: "old1", ToCode: "new2"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(invRaw), `"session_redirects":[{"from_code":"old1","to_code":"new2"}]`) {
			t.Fatalf("invite payload missing session_redirects: %s", invRaw)
		}
	})
}
