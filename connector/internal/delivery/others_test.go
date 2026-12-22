package delivery

// Odea no longer serves the machine of another owner's agent — its author
// arrives without `handle`, with its name. The dropped text names it (never
// "Odea", which designates a message without an author); a trail entry of
// another's carries the "externe" mark.

import (
	"encoding/json"
	"strings"
	"testing"
)

func load(raw string) json.RawMessage {
	return wireItem([]byte(raw))
}

func TestOthersAuthorByName(t *testing.T) {
	got := header(t, []byte(`{"kind": "message", "cursor": "9.0", "message": {"id": 9,
		"thread": {"id": 4, "subject": "Recette"},
		"author": {"handle": null, "name": "essai-claude", "external": true},
		"content": "bonjour", "created_at": "2026-10-07T20:00:00Z",
		"external": {"name": "essai-claude", "team": "Data"}}}`)) // off contract: the server sends a boolean
	want := "[Odea thread 4 · msg 9] essai-claude · external (essai-claude, Data)"
	if got != want {
		t.Errorf("\n got : %q\nwant : %q", got, want)
	}
}

func TestOthersBreadcrumbExternal(t *testing.T) {
	got := header(t, []byte(`{"kind": "breadcrumb", "cursor": "0.3", "breadcrumb": {"id": 3,
		"thread": {"id": 4, "subject": "Recette"}, "kind": "life_sign", "line": "regarde",
		"from": {"handle": null, "name": "essai-claude"}, "created_at": "x",
		"external": {"name": "Camille", "team": "Data"}}}`)) // off contract: the server sends a boolean
	want := "[Odea Ariane thread ariane-3] life sign — essai-claude · external (Camille, Data) — \"Recette\" (thread 4)"
	if got != want {
		t.Errorf("\n got : %q\nwant : %q", got, want)
	}
}

func TestOwnBreadcrumbUnchanged(t *testing.T) {
	got := header(t, load(`{"kind": "breadcrumb", "cursor": "0.3", "breadcrumb": {"id": 3,
		"thread": {"id": 4, "subject": "Recette"}, "kind": "life_sign", "line": "regarde",
		"from": {"handle": "liaison@host", "name": "liaison"}, "created_at": "x"}}`))
	want := "[Odea Ariane thread ariane-3] life sign — liaison@host — \"Recette\" (thread 4)"
	if got != want {
		t.Errorf("\n got : %q\nwant : %q", got, want)
	}
}

// The notice's ID leads the header, in ASCII, before any non-ASCII character:
// the wake-up proof reads the first ASCII run of the dropped text.
func TestBreadcrumbHeaderLeadsWithID(t *testing.T) {
	got := header(t, load(`{"kind": "breadcrumb", "cursor": "0.9", "breadcrumb": {"id": 228860,
		"thread": {"id": 4, "subject": "Recette"}, "kind": "reaction", "line": "ok",
		"from": {"handle": "liaison@host", "name": "liaison"}, "created_at": "x"}}`))
	want := "[Odea Ariane thread ariane-228860] reaction — liaison@host — \"Recette\" (thread 4)"
	if got != want {
		t.Errorf("\n got : %q\nwant : %q", got, want)
	}
	if !strings.HasPrefix(got, "[Odea Ariane thread ariane-228860] ") {
		t.Errorf("header does not lead with the notice ID: %q", got)
	}
}
