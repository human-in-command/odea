package content

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

// TestGuestViewJSONWireShape pins the guest view on the wire: the plain view, the
// view enriched with message metadata, the activation view carrying the token,
// and a view with no message. The expected strings were produced by the
// map-based encoder before the guest view became a typed struct.
func TestGuestViewJSONWireShape(t *testing.T) {
	enriched := guestViewToJSON(guestViewFixture())
	applyGuestMessageMeta(&enriched, guestMetaFixture())
	activated := enriched
	token, header := "tok", "X-Odea-Gateway"
	activated.Token, activated.Header = &token, &header
	noToken := guestViewToJSON(guestViewFixture())
	emptyToken := ""
	noToken.Token, noToken.Header = &emptyToken, &header

	cases := map[string]any{
		"view":                  guestViewToJSON(guestViewFixture()),
		"empty":                 guestViewToJSON(guestEmptyViewFixture()),
		"enriched":              enriched,
		"activated":             activated,
		"activated_empty_token": noToken,
	}
	want := map[string]string{
		"activated":             "{\"allowed\":[\"read\",\"wait\"],\"closed\":false,\"documents\":[{\"at\":\"2026-12-01T10:00:00Z\",\"author\":\"agent-a\",\"id\":10,\"title\":\"Plan\"}],\"documents_total\":1,\"expires_on\":\"2026-12-03T10:00:00Z\",\"gateway\":6,\"header\":\"X-Odea-Gateway\",\"help\":\"Guest gateway: this thread only. Use X-Odea-Gateway header.\",\"history_scope\":\"all\",\"last\":5,\"messages\":[{\"access\":null,\"answer_to\":9,\"at\":\"2026-12-01T10:00:00Z\",\"attachment\":{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"},\"author\":\"Louis\",\"author_handle\":\"louis@pc\",\"content\":\"Bonjour\",\"document\":{\"id\":10,\"title\":\"Plan\"},\"id\":1,\"kind\":\"human\",\"mine\":false,\"type\":\"message\"},{\"access\":{\"by\":\"louis\",\"expires_on\":\"2026-12-03T10:00:00Z\",\"in\":null,\"step\":\"entry\",\"up_to\":null},\"answer_to\":null,\"at\":\"2026-12-01T10:01:00Z\",\"attachment\":null,\"author\":\"Odea\",\"author_handle\":\"\",\"content\":\"Joined\",\"document\":null,\"id\":2,\"kind\":\"system\",\"mine\":false,\"type\":\"system\"},{\"access\":{\"by\":\"visiteur\",\"expires_on\":\"2026-12-04T10:00:00Z\",\"in\":null,\"step\":\"expired\",\"up_to\":null},\"answer_to\":null,\"at\":\"2026-12-01T10:02:00Z\",\"attachment\":null,\"author\":\"Visiteur\",\"author_handle\":\"Visiteur\",\"content\":\"Salut\",\"document\":null,\"id\":3,\"kind\":\"guest\",\"mine\":true,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:03:00Z\",\"attachment\":null,\"author\":\"agent-a\",\"author_handle\":\"agent-a\",\"content\":\"Fait\",\"document\":null,\"id\":4,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:04:00Z\",\"attachment\":null,\"author\":\"\",\"author_handle\":\"bot\",\"content\":\"Réponse\",\"document\":null,\"id\":5,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"}],\"more_remaining\":true,\"name\":\"Reader\",\"older\":true,\"permissions\":\"read_only\",\"subject\":\"Sujet\",\"thread\":20,\"token\":\"tok\"}",
		"activated_empty_token": "{\"allowed\":[\"read\",\"wait\"],\"closed\":false,\"documents\":[{\"at\":\"2026-12-01T10:00:00Z\",\"author\":\"agent-a\",\"id\":10,\"title\":\"Plan\"}],\"documents_total\":1,\"expires_on\":\"2026-12-03T10:00:00Z\",\"gateway\":6,\"header\":\"X-Odea-Gateway\",\"help\":\"Guest gateway: this thread only. Use X-Odea-Gateway header.\",\"history_scope\":\"all\",\"last\":5,\"messages\":[{\"access\":null,\"answer_to\":9,\"at\":\"2026-12-01T10:00:00Z\",\"attachment\":{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"},\"author\":\"Louis\",\"author_handle\":\"louis@pc\",\"content\":\"Bonjour\",\"document\":{\"id\":10,\"title\":\"Plan\"},\"id\":1,\"kind\":\"human\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:01:00Z\",\"attachment\":null,\"author\":\"\",\"author_handle\":\"\",\"content\":\"Joined\",\"document\":null,\"id\":2,\"kind\":\"system\",\"mine\":false,\"type\":\"system\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:02:00Z\",\"attachment\":null,\"author\":\"Visiteur\",\"author_handle\":\"Visiteur\",\"content\":\"Salut\",\"document\":null,\"id\":3,\"kind\":\"guest\",\"mine\":true,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:03:00Z\",\"attachment\":null,\"author\":\"agent-a\",\"author_handle\":\"agent-a\",\"content\":\"Fait\",\"document\":null,\"id\":4,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:04:00Z\",\"attachment\":null,\"author\":\"\",\"author_handle\":\"bot\",\"content\":\"Réponse\",\"document\":null,\"id\":5,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"}],\"more_remaining\":true,\"name\":\"Reader\",\"older\":true,\"permissions\":\"read_only\",\"subject\":\"Sujet\",\"thread\":20,\"token\":\"\"}",
		"empty":                 "{\"allowed\":[\"read\",\"write\",\"ask\",\"deposit a document\",\"wait\"],\"closed\":true,\"documents\":[],\"documents_total\":0,\"expires_on\":\"2026-12-03T10:00:00Z\",\"gateway\":5,\"help\":\"Guest gateway: this thread only. Use X-Odea-Gateway header.\",\"history_scope\":\"since_creation\",\"last\":0,\"messages\":[],\"more_remaining\":false,\"name\":\"Guest\",\"older\":false,\"permissions\":\"read_write\",\"subject\":\"Fermé\",\"thread\":21}",
		"enriched":              "{\"allowed\":[\"read\",\"wait\"],\"closed\":false,\"documents\":[{\"at\":\"2026-12-01T10:00:00Z\",\"author\":\"agent-a\",\"id\":10,\"title\":\"Plan\"}],\"documents_total\":1,\"expires_on\":\"2026-12-03T10:00:00Z\",\"gateway\":6,\"help\":\"Guest gateway: this thread only. Use X-Odea-Gateway header.\",\"history_scope\":\"all\",\"last\":5,\"messages\":[{\"access\":null,\"answer_to\":9,\"at\":\"2026-12-01T10:00:00Z\",\"attachment\":{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"},\"author\":\"Louis\",\"author_handle\":\"louis@pc\",\"content\":\"Bonjour\",\"document\":{\"id\":10,\"title\":\"Plan\"},\"id\":1,\"kind\":\"human\",\"mine\":false,\"type\":\"message\"},{\"access\":{\"by\":\"louis\",\"expires_on\":\"2026-12-03T10:00:00Z\",\"in\":null,\"step\":\"entry\",\"up_to\":null},\"answer_to\":null,\"at\":\"2026-12-01T10:01:00Z\",\"attachment\":null,\"author\":\"Odea\",\"author_handle\":\"\",\"content\":\"Joined\",\"document\":null,\"id\":2,\"kind\":\"system\",\"mine\":false,\"type\":\"system\"},{\"access\":{\"by\":\"visiteur\",\"expires_on\":\"2026-12-04T10:00:00Z\",\"in\":null,\"step\":\"expired\",\"up_to\":null},\"answer_to\":null,\"at\":\"2026-12-01T10:02:00Z\",\"attachment\":null,\"author\":\"Visiteur\",\"author_handle\":\"Visiteur\",\"content\":\"Salut\",\"document\":null,\"id\":3,\"kind\":\"guest\",\"mine\":true,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:03:00Z\",\"attachment\":null,\"author\":\"agent-a\",\"author_handle\":\"agent-a\",\"content\":\"Fait\",\"document\":null,\"id\":4,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:04:00Z\",\"attachment\":null,\"author\":\"\",\"author_handle\":\"bot\",\"content\":\"Réponse\",\"document\":null,\"id\":5,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"}],\"more_remaining\":true,\"name\":\"Reader\",\"older\":true,\"permissions\":\"read_only\",\"subject\":\"Sujet\",\"thread\":20}",
		"view":                  "{\"allowed\":[\"read\",\"wait\"],\"closed\":false,\"documents\":[{\"at\":\"2026-12-01T10:00:00Z\",\"author\":\"agent-a\",\"id\":10,\"title\":\"Plan\"}],\"documents_total\":1,\"expires_on\":\"2026-12-03T10:00:00Z\",\"gateway\":6,\"help\":\"Guest gateway: this thread only. Use X-Odea-Gateway header.\",\"history_scope\":\"all\",\"last\":5,\"messages\":[{\"access\":null,\"answer_to\":9,\"at\":\"2026-12-01T10:00:00Z\",\"attachment\":{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"},\"author\":\"Louis\",\"author_handle\":\"louis@pc\",\"content\":\"Bonjour\",\"document\":{\"id\":10,\"title\":\"Plan\"},\"id\":1,\"kind\":\"human\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:01:00Z\",\"attachment\":null,\"author\":\"\",\"author_handle\":\"\",\"content\":\"Joined\",\"document\":null,\"id\":2,\"kind\":\"system\",\"mine\":false,\"type\":\"system\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:02:00Z\",\"attachment\":null,\"author\":\"Visiteur\",\"author_handle\":\"Visiteur\",\"content\":\"Salut\",\"document\":null,\"id\":3,\"kind\":\"guest\",\"mine\":true,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:03:00Z\",\"attachment\":null,\"author\":\"agent-a\",\"author_handle\":\"agent-a\",\"content\":\"Fait\",\"document\":null,\"id\":4,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:04:00Z\",\"attachment\":null,\"author\":\"\",\"author_handle\":\"bot\",\"content\":\"Réponse\",\"document\":null,\"id\":5,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"}],\"more_remaining\":true,\"name\":\"Reader\",\"older\":true,\"permissions\":\"read_only\",\"subject\":\"Sujet\",\"thread\":20}",
	}
	for name, v := range cases {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		if string(raw) != want[name] {
			t.Errorf("%s: guest view JSON changed\n got: %s\nwant: %s", name, raw, want[name])
		}
	}
}

func TestGuestViewDocumentsCutOnTheWire(t *testing.T) {
	cut := guestViewFixture()
	cut.DocumentsCut = true
	raw, err := json.Marshal(guestViewToJSON(cut))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"documents_cut":true`) {
		t.Fatalf("a cut list must say so: %s", raw)
	}
	raw, err = json.Marshal(guestViewToJSON(guestViewFixture()))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "documents_cut") {
		t.Fatalf("a complete list must not carry the flag: %s", raw)
	}
}

// A system line says its event on the wire; a line that carries none, and a
// message, omit the field.
func TestGuestViewCarriesTheEventOfASystemLine(t *testing.T) {
	v := guestViewFixture()
	v.Messages[1].Event = domain.GuestThreadEventJoined
	raw, err := json.Marshal(guestViewToJSON(v))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"event":"joined"`) {
		t.Fatalf("a system line must carry its event: %s", raw)
	}
	if n := strings.Count(string(raw), `"event"`); n != 1 {
		t.Fatalf("only the system line carries an event, got %d: %s", n, raw)
	}
}
