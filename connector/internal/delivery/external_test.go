package delivery

// The "externe" mark in the header of the dropped text, when Odea serves it
// (`message.external`); nothing otherwise.

import (
	"encoding/json"
	"strings"
	"testing"
)

func externalItem(external string) json.RawMessage {
	ext := ""
	if external != "" {
		ext = `, "external": ` + external
	}
	return []byte(`{"kind": "message", "cursor": "9.0", "message": {"id": 9,
		"thread": {"id": 4, "subject": "Recette"}, "author": {"handle": "essai@pc"},
		"content": "bonjour", "created_at": "2026-10-07T20:00:00Z"` + ext + `}}`)
}

func header(t *testing.T, item json.RawMessage) string {
	t.Helper()
	m, err := Normalize(item)
	if err != nil {
		t.Fatal(err)
	}
	return strings.SplitN(Format(m, false, false, "commande"), "\n", 2)[0]
}

func TestExternalWithTeam(t *testing.T) {
	got := header(t, externalItem(`{"name": "Essai", "team": "Recette"}`))
	want := "[Odea thread 4 · msg 9] essai@pc · external (Essai, Recette)"
	if got != want {
		t.Errorf("\n got : %q\nwant : %q", got, want)
	}
}

func TestExternalWithoutTeam(t *testing.T) {
	got := header(t, externalItem(`{"name": "Essai", "team": null}`))
	if !strings.HasSuffix(got, " · external (Essai)") {
		t.Errorf("got %q", got)
	}
}

func TestWithoutMentionNothingChanges(t *testing.T) {
	for _, ext := range []string{"", "null"} {
		got := header(t, externalItem(ext))
		if got != "[Odea thread 4 · msg 9] essai@pc" {
			t.Errorf("external=%q : got %q", ext, got)
		}
	}
}
