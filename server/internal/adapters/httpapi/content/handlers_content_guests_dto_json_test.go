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
		"activated":             "{\"allowed\":[\"read\",\"wait\"],\"closed\":false,\"documents\":[{\"at\":\"2026-12-01T10:00:00Z\",\"author\":\"agent-a\",\"id\":10,\"title\":\"Plan\"}],\"documents_total\":1,\"expires_on\":\"2026-12-03T10:00:00Z\",\"gateway\":6,\"header\":\"X-Odea-Gateway\",\"help\":\"Guest gateway: this thread only. Use X-Odea-Gateway header.\",\"history_scope\":\"all\",\"last\":5,\"messages\":[{\"access\":null,\"answer_to\":9,\"at\":\"2026-12-01T10:00:00Z\",\"attachment\":{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"},\"attachments\":[{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"}],\"author\":\"Louis\",\"author_handle\":\"louis@pc\",\"content\":\"Bonjour\",\"document\":{\"id\":10,\"title\":\"Plan\"},\"id\":1,\"kind\":\"human\",\"mine\":false,\"type\":\"message\"},{\"access\":{\"by\":\"louis\",\"expires_on\":\"2026-12-03T10:00:00Z\",\"in\":null,\"step\":\"entry\",\"up_to\":null},\"answer_to\":null,\"at\":\"2026-12-01T10:01:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"Odea\",\"author_handle\":\"\",\"content\":\"Joined\",\"document\":null,\"id\":2,\"kind\":\"system\",\"mine\":false,\"type\":\"system\"},{\"access\":{\"by\":\"visiteur\",\"expires_on\":\"2026-12-04T10:00:00Z\",\"in\":null,\"step\":\"expired\",\"up_to\":null},\"answer_to\":null,\"at\":\"2026-12-01T10:02:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"Visiteur\",\"author_handle\":\"Visiteur\",\"content\":\"Salut\",\"document\":null,\"id\":3,\"kind\":\"guest\",\"mine\":true,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:03:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"agent-a\",\"author_handle\":\"agent-a\",\"content\":\"Fait\",\"document\":null,\"id\":4,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:04:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"\",\"author_handle\":\"bot\",\"content\":\"Réponse\",\"document\":null,\"id\":5,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"}],\"more_remaining\":true,\"name\":\"Reader\",\"older\":true,\"permissions\":\"read_only\",\"subject\":\"Sujet\",\"thread\":20,\"token\":\"tok\"}",
		"activated_empty_token": "{\"allowed\":[\"read\",\"wait\"],\"closed\":false,\"documents\":[{\"at\":\"2026-12-01T10:00:00Z\",\"author\":\"agent-a\",\"id\":10,\"title\":\"Plan\"}],\"documents_total\":1,\"expires_on\":\"2026-12-03T10:00:00Z\",\"gateway\":6,\"header\":\"X-Odea-Gateway\",\"help\":\"Guest gateway: this thread only. Use X-Odea-Gateway header.\",\"history_scope\":\"all\",\"last\":5,\"messages\":[{\"access\":null,\"answer_to\":9,\"at\":\"2026-12-01T10:00:00Z\",\"attachment\":{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"},\"attachments\":[{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"}],\"author\":\"Louis\",\"author_handle\":\"louis@pc\",\"content\":\"Bonjour\",\"document\":{\"id\":10,\"title\":\"Plan\"},\"id\":1,\"kind\":\"human\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:01:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"\",\"author_handle\":\"\",\"content\":\"Joined\",\"document\":null,\"id\":2,\"kind\":\"system\",\"mine\":false,\"type\":\"system\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:02:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"Visiteur\",\"author_handle\":\"Visiteur\",\"content\":\"Salut\",\"document\":null,\"id\":3,\"kind\":\"guest\",\"mine\":true,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:03:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"agent-a\",\"author_handle\":\"agent-a\",\"content\":\"Fait\",\"document\":null,\"id\":4,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:04:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"\",\"author_handle\":\"bot\",\"content\":\"Réponse\",\"document\":null,\"id\":5,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"}],\"more_remaining\":true,\"name\":\"Reader\",\"older\":true,\"permissions\":\"read_only\",\"subject\":\"Sujet\",\"thread\":20,\"token\":\"\"}",
		"empty":                 "{\"allowed\":[\"read\",\"write\",\"ask\",\"deposit a document\",\"wait\"],\"closed\":true,\"documents\":[],\"documents_total\":0,\"expires_on\":\"2026-12-03T10:00:00Z\",\"gateway\":5,\"help\":\"Guest gateway: this thread only. Use X-Odea-Gateway header.\",\"history_scope\":\"since_creation\",\"last\":0,\"messages\":[],\"more_remaining\":false,\"name\":\"Guest\",\"older\":false,\"permissions\":\"read_write\",\"subject\":\"Fermé\",\"thread\":21}",
		"enriched":              "{\"allowed\":[\"read\",\"wait\"],\"closed\":false,\"documents\":[{\"at\":\"2026-12-01T10:00:00Z\",\"author\":\"agent-a\",\"id\":10,\"title\":\"Plan\"}],\"documents_total\":1,\"expires_on\":\"2026-12-03T10:00:00Z\",\"gateway\":6,\"help\":\"Guest gateway: this thread only. Use X-Odea-Gateway header.\",\"history_scope\":\"all\",\"last\":5,\"messages\":[{\"access\":null,\"answer_to\":9,\"at\":\"2026-12-01T10:00:00Z\",\"attachment\":{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"},\"attachments\":[{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"}],\"author\":\"Louis\",\"author_handle\":\"louis@pc\",\"content\":\"Bonjour\",\"document\":{\"id\":10,\"title\":\"Plan\"},\"id\":1,\"kind\":\"human\",\"mine\":false,\"type\":\"message\"},{\"access\":{\"by\":\"louis\",\"expires_on\":\"2026-12-03T10:00:00Z\",\"in\":null,\"step\":\"entry\",\"up_to\":null},\"answer_to\":null,\"at\":\"2026-12-01T10:01:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"Odea\",\"author_handle\":\"\",\"content\":\"Joined\",\"document\":null,\"id\":2,\"kind\":\"system\",\"mine\":false,\"type\":\"system\"},{\"access\":{\"by\":\"visiteur\",\"expires_on\":\"2026-12-04T10:00:00Z\",\"in\":null,\"step\":\"expired\",\"up_to\":null},\"answer_to\":null,\"at\":\"2026-12-01T10:02:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"Visiteur\",\"author_handle\":\"Visiteur\",\"content\":\"Salut\",\"document\":null,\"id\":3,\"kind\":\"guest\",\"mine\":true,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:03:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"agent-a\",\"author_handle\":\"agent-a\",\"content\":\"Fait\",\"document\":null,\"id\":4,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:04:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"\",\"author_handle\":\"bot\",\"content\":\"Réponse\",\"document\":null,\"id\":5,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"}],\"more_remaining\":true,\"name\":\"Reader\",\"older\":true,\"permissions\":\"read_only\",\"subject\":\"Sujet\",\"thread\":20}",
		"view":                  "{\"allowed\":[\"read\",\"wait\"],\"closed\":false,\"documents\":[{\"at\":\"2026-12-01T10:00:00Z\",\"author\":\"agent-a\",\"id\":10,\"title\":\"Plan\"}],\"documents_total\":1,\"expires_on\":\"2026-12-03T10:00:00Z\",\"gateway\":6,\"help\":\"Guest gateway: this thread only. Use X-Odea-Gateway header.\",\"history_scope\":\"all\",\"last\":5,\"messages\":[{\"access\":null,\"answer_to\":9,\"at\":\"2026-12-01T10:00:00Z\",\"attachment\":{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"},\"attachments\":[{\"content_type\":\"application/pdf\",\"id\":12,\"image\":false,\"name\":\"plan.pdf\"}],\"author\":\"Louis\",\"author_handle\":\"louis@pc\",\"content\":\"Bonjour\",\"document\":{\"id\":10,\"title\":\"Plan\"},\"id\":1,\"kind\":\"human\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:01:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"\",\"author_handle\":\"\",\"content\":\"Joined\",\"document\":null,\"id\":2,\"kind\":\"system\",\"mine\":false,\"type\":\"system\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:02:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"Visiteur\",\"author_handle\":\"Visiteur\",\"content\":\"Salut\",\"document\":null,\"id\":3,\"kind\":\"guest\",\"mine\":true,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:03:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"agent-a\",\"author_handle\":\"agent-a\",\"content\":\"Fait\",\"document\":null,\"id\":4,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"},{\"access\":null,\"answer_to\":null,\"at\":\"2026-12-01T10:04:00Z\",\"attachment\":null,\"attachments\":[],\"author\":\"\",\"author_handle\":\"bot\",\"content\":\"Réponse\",\"document\":null,\"id\":5,\"kind\":\"agent\",\"mine\":false,\"type\":\"message\"}],\"more_remaining\":true,\"name\":\"Reader\",\"older\":true,\"permissions\":\"read_only\",\"subject\":\"Sujet\",\"thread\":20}",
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

func TestGuestViewCarriesTheEventOfASystemLine(t *testing.T) {
	view := guestViewFixture()
	view.Messages[1].Event = domain.GuestThreadEventJoined
	raw, err := json.Marshal(guestViewToJSON(view))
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

func TestGuestMessageListsEveryFileItCarries(t *testing.T) {
	view := guestViewFixture()
	view.Messages = []domain.GatewayMessage{
		{ID: 1, Kind: "message", Author: "a", AuthorKind: "agent", Content: "none", CreatedAt: wireFixtureAt},
		{ID: 2, Kind: "message", Author: "a", AuthorKind: "agent", Content: "one", CreatedAt: wireFixtureAt,
			Attachments: []domain.GatewayMessageFile{{ID: 12, Name: "plan.pdf", ContentType: "application/pdf"}}},
		{ID: 3, Kind: "message", Author: "a", AuthorKind: "agent", Content: "three", CreatedAt: wireFixtureAt,
			Attachments: []domain.GatewayMessageFile{
				{ID: 12, Name: "plan.pdf", ContentType: "application/pdf"},
				{ID: 13, Name: "photo.png", ContentType: "image/png"},
				{ID: 14, Name: "notes.txt", ContentType: "text/plain"},
			}},
	}
	raw, err := json.Marshal(guestViewToJSON(view))
	if err != nil {
		t.Fatal(err)
	}
	none := `"attachment":null,"attachments":[]`
	one := `"attachment":{"content_type":"application/pdf","id":12,"image":false,"name":"plan.pdf"},"attachments":[{"content_type":"application/pdf","id":12,"image":false,"name":"plan.pdf"}]`
	three := `"attachment":{"content_type":"application/pdf","id":12,"image":false,"name":"plan.pdf"},"attachments":[{"content_type":"application/pdf","id":12,"image":false,"name":"plan.pdf"},{"content_type":"image/png","id":13,"image":true,"name":"photo.png"},{"content_type":"text/plain; charset=utf-8","id":14,"image":false,"name":"notes.txt"}]`
	got := string(raw)
	for _, want := range []string{none, one, three} {
		if !strings.Contains(got, want) {
			t.Errorf("the wire must carry %s\n got: %s", want, got)
		}
	}
}
